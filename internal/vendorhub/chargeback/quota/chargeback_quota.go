// Package quota holds the chargeback quota records of vendorhub's chargeback work, and the rules, stores, and
// calculations around them.
package quota

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackQuotaStatus where a chargeback quota is in its life cycle.
type ChargebackQuotaStatus string

const (
	ChargebackQuotaStatusOpen     ChargebackQuotaStatus = "open"
	ChargebackQuotaStatusInReview ChargebackQuotaStatus = "in_review"
	ChargebackQuotaStatusResolved ChargebackQuotaStatus = "resolved"
	ChargebackQuotaStatusReopened ChargebackQuotaStatus = "reopened"
	ChargebackQuotaStatusArchived ChargebackQuotaStatus = "archived"
)

// ChargebackQuota is one chargeback quota, with what the planners need to act on it.
type ChargebackQuota struct {
	Code         string
	Label        string
	DiscountRate float64
	Ceiling      float64
	Ratio        float64
	Score        float64
	Attempts     int
	PromoCode    string
	Segment      string
	Discount     float64
	Status       ChargebackQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackQuota) IsTerminal() bool {
	switch c.Status {
	case ChargebackQuotaStatusArchived:
		return true
	}
	return false
}

func (c *ChargebackQuota) CanMoveTo(next ChargebackQuotaStatus) bool {
	switch c.Status {
	case ChargebackQuotaStatusOpen:
		switch next {
		case ChargebackQuotaStatusArchived:
			return true
		}
		return false
	case ChargebackQuotaStatusInReview:
		switch next {
		case ChargebackQuotaStatusResolved, ChargebackQuotaStatusArchived:
			return true
		}
		return false
	case ChargebackQuotaStatusResolved:
		return next == ChargebackQuotaStatusReopened
	case ChargebackQuotaStatusReopened:
		switch next {
		case ChargebackQuotaStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackQuota) MoveTo(next ChargebackQuotaStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback quota %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackQuota) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "chargeback quota", c.Code)
}

func (c *ChargebackQuota) WeightedTotal() float64 {
	return math.Round(c.Ceiling*c.Ratio*100) / 100
}

func (c *ChargebackQuota) Copy() *ChargebackQuota {
	return &ChargebackQuota{
		Code:         c.Code,
		Label:        c.Label,
		DiscountRate: c.DiscountRate,
		Ceiling:      c.Ceiling,
		Ratio:        c.Ratio,
		Score:        c.Score,
		Attempts:     c.Attempts,
		PromoCode:    c.PromoCode,
		Segment:      c.Segment,
		Discount:     c.Discount,
		Status:       c.Status,
	}
}

func (c *ChargebackQuota) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewChargebackQuota starts a chargeback quota in status open.
func NewChargebackQuota(code string, label string) *ChargebackQuota {
	return &ChargebackQuota{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Ceiling:      0.0,
		Ratio:        0.0,
		Score:        0.0,
		Attempts:     0,
		PromoCode:    "",
		Segment:      "",
		Discount:     0.0,
		Status:       ChargebackQuotaStatusOpen,
	}
}

// ChargebackQuotaRule is a rule a chargeback quota must pass. Check returns its problems, or none.
type ChargebackQuotaRule interface {
	Check(item *ChargebackQuota) []string
}

type ChargebackQuotaSegmentLengthRule struct {
	MaxLength int
}

var _ ChargebackQuotaRule = (*ChargebackQuotaSegmentLengthRule)(nil)

func (c *ChargebackQuotaSegmentLengthRule) Check(item *ChargebackQuota) []string {
	size := len(item.Segment)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackQuotaCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackQuotaRule = (*ChargebackQuotaCodeLengthRule)(nil)

func (c *ChargebackQuotaCodeLengthRule) Check(item *ChargebackQuota) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackQuotaRequiredCodeRule struct {
	Message string
}

var _ ChargebackQuotaRule = (*ChargebackQuotaRequiredCodeRule)(nil)

func (c *ChargebackQuotaRequiredCodeRule) Check(item *ChargebackQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackQuotaCodePrefixRule struct {
	Prefix string
}

var _ ChargebackQuotaRule = (*ChargebackQuotaCodePrefixRule)(nil)

func (c *ChargebackQuotaCodePrefixRule) Check(item *ChargebackQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackQuotaRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackQuotaRule = (*ChargebackQuotaRatioRangeRule)(nil)

func (c *ChargebackQuotaRatioRangeRule) Check(item *ChargebackQuota) []string {
	value := item.Ratio
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ChargebackQuotaValidator runs every rule of a chargeback quota.
type ChargebackQuotaValidator struct {
	Rules []ChargebackQuotaRule
}

func (c *ChargebackQuotaValidator) Validate(item *ChargebackQuota) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (c *ChargebackQuotaValidator) RequireValid(item *ChargebackQuota) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackQuotaValidator) ValidateAll(items []*ChargebackQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackQuotaValidator() *ChargebackQuotaValidator {
	return &ChargebackQuotaValidator{
		Rules: []ChargebackQuotaRule{
			&ChargebackQuotaSegmentLengthRule{MaxLength: 3600},
			&ChargebackQuotaCodeLengthRule{MaxLength: 1000},
			&ChargebackQuotaRequiredCodeRule{Message: "chargeback quota needs an entry"},
			&ChargebackQuotaCodePrefixRule{Prefix: "X"},
			&ChargebackQuotaRatioRangeRule{Min: 0.4, Max: 1929.2},
		},
	}
}

// ChargebackQuotaStep is one step of the chargeback quota calculation.
type ChargebackQuotaStep interface {
	Describe() string
	Adjust(item *ChargebackQuota, value float64) float64
}

type PercentChargebackQuotaAdjuster struct {
	Percent float64
}

var _ ChargebackQuotaStep = (*PercentChargebackQuotaAdjuster)(nil)

func (p *PercentChargebackQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackQuotaAdjuster) Adjust(item *ChargebackQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingChargebackQuotaAdjuster struct {
	Step float64
}

var _ ChargebackQuotaStep = (*RoundingChargebackQuotaAdjuster)(nil)

func (r *RoundingChargebackQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackQuotaAdjuster) Adjust(item *ChargebackQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedChargebackQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackQuotaStep = (*FlaggedChargebackQuotaAdjuster)(nil)

func (f *FlaggedChargebackQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackQuotaAdjuster) Adjust(item *ChargebackQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapChargebackQuotaAdjuster struct {
	Cap float64
}

var _ ChargebackQuotaStep = (*CapChargebackQuotaAdjuster)(nil)

func (c *CapChargebackQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackQuotaAdjuster) Adjust(item *ChargebackQuota, value float64) float64 {
	return min(value, c.Cap)
}

type ChargebackQuotaRatioOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackQuotaStep = (*ChargebackQuotaRatioOffsetAdjuster)(nil)

func (c *ChargebackQuotaRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", c.Weight)
}

func (c *ChargebackQuotaRatioOffsetAdjuster) Adjust(item *ChargebackQuota, value float64) float64 {
	return value + item.Ratio*c.Weight
}

type TieredChargebackQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackQuotaStep = (*TieredChargebackQuotaAdjuster)(nil)

func (tcqa *TieredChargebackQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqa.Bounds))
}

func (tcqa *TieredChargebackQuotaAdjuster) Adjust(item *ChargebackQuota, value float64) float64 {
	for index := range len(tcqa.Bounds) {
		if value <= tcqa.Bounds[index] && index < len(tcqa.Rates) {
			return value * tcqa.Rates[index]
		}
	}
	return value
}

// ChargebackQuotaEngine runs the chargeback quota steps in order and keeps a trace of each.
type ChargebackQuotaEngine struct {
	Steps   []ChargebackQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackQuotaEngine) Price(item *ChargebackQuota) float64 {
	current := item.WeightedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackQuotaEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackQuotaEngine) EvaluateAll(items []*ChargebackQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChargebackQuotaEngine(flagsValue *flags.Registry) *ChargebackQuotaEngine {
	return &ChargebackQuotaEngine{
		Steps: []ChargebackQuotaStep{
			&PercentChargebackQuotaAdjuster{Percent: 17.6},
			&RoundingChargebackQuotaAdjuster{Step: 0.1},
			&FlaggedChargebackQuotaAdjuster{Flags: flagsValue, Flag: "chargeback-quota-batched", Percent: -5.4},
			&CapChargebackQuotaAdjuster{Cap: 32194.0},
			&ChargebackQuotaRatioOffsetAdjuster{Weight: 0.65},
			&TieredChargebackQuotaAdjuster{
				Bounds: []float64{2907.0, 5204.0, 7913.0, 8633.0},
				Rates:  []float64{1.11, 0.81, 1.08, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 82233.1,
	}
}

// ChargebackQuotaView how screens and exports show a chargeback quota.
type ChargebackQuotaView struct {
	Code         string
	Label        string
	DiscountRate string
	Ceiling      string
	Ratio        string
	ScoreText    string
	Attempts     string
	PromoCode    string
	Segment      string
	DiscountText string
	StatusLabel  string
}

func ToChargebackQuotaView(item *ChargebackQuota) *ChargebackQuotaView {
	return &ChargebackQuotaView{
		Code:         item.Code,
		Label:        item.Label,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		PromoCode:    item.PromoCode,
		Segment:      text.Truncate(item.Segment, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackQuotaViews(items []*ChargebackQuota) []*ChargebackQuotaView {
	views := []*ChargebackQuotaView{}
	for _, item := range items {
		views = append(views, ToChargebackQuotaView(item))
	}
	return views
}

func SumChargebackQuotaView(view *ChargebackQuotaView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedDiscountRate + parsedCeiling + parsedRatio, nil
}

// ChargebackQuotaReport totals of chargeback quotas by segment.
type ChargebackQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackQuotaReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackQuotaReport(title string, items []*ChargebackQuota, clockValue clock.Clock) *ChargebackQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &ChargebackQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeChargebackQuota runs the default retry policy against a probe that succeeds late.
func ProbeChargebackQuota() int {
	policy := retry.DefaultPolicy("chargeback-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ChargebackQuotaBudgetFit counts how many amounts fit in a budget of 36751.0, in order.
func ChargebackQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36751.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeChargebackQuotaCode puts a chargeback quota code in its canonical CQ- form.
func NormalizeChargebackQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQ-") {
		return clean
	}
	return fmt.Sprintf("CQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ChargebackQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
