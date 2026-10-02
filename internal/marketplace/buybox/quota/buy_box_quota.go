// Package quota holds the buy box quota records of marketplace's buy box work, and the rules, stores, and
// calculations around them.
package quota

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxQuotaStatus where a buy box quota is in its life cycle.
type BuyBoxQuotaStatus string

const (
	BuyBoxQuotaStatusProposed  BuyBoxQuotaStatus = "proposed"
	BuyBoxQuotaStatusApproved  BuyBoxQuotaStatus = "approved"
	BuyBoxQuotaStatusRejected  BuyBoxQuotaStatus = "rejected"
	BuyBoxQuotaStatusWithdrawn BuyBoxQuotaStatus = "withdrawn"
)

// BuyBoxQuota is a buy box quota. Its code is unique within a tenant.
type BuyBoxQuota struct {
	Code       string
	Title      string
	Locale     string
	Checksum   string
	GraceDays  int
	StartsAt   int
	WindowDays int
	Status     BuyBoxQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxQuota) IsTerminal() bool {
	switch b.Status {
	case BuyBoxQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (b *BuyBoxQuota) CanMoveTo(next BuyBoxQuotaStatus) bool {
	switch b.Status {
	case BuyBoxQuotaStatusProposed:
		return next == BuyBoxQuotaStatusWithdrawn
	case BuyBoxQuotaStatusApproved:
		switch next {
		case BuyBoxQuotaStatusRejected, BuyBoxQuotaStatusWithdrawn:
			return true
		}
		return false
	case BuyBoxQuotaStatusRejected:
		return next == BuyBoxQuotaStatusWithdrawn
	}
	return false
}

func (b *BuyBoxQuota) MoveTo(next BuyBoxQuotaStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box quota %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BuyBoxQuota) Label() string {
	return fmt.Sprintf("%v %v", "buy box quota", b.Code)
}

func (b *BuyBoxQuota) NetLoad() float64 {
	return math.Round((float64(b.StartsAt)+float64(b.WindowDays))*100) / 100
}

func (b *BuyBoxQuota) Copy() *BuyBoxQuota {
	return &BuyBoxQuota{
		Code:       b.Code,
		Title:      b.Title,
		Locale:     b.Locale,
		Checksum:   b.Checksum,
		GraceDays:  b.GraceDays,
		StartsAt:   b.StartsAt,
		WindowDays: b.WindowDays,
		Status:     b.Status,
	}
}

func (b *BuyBoxQuota) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBuyBoxQuota starts a buy box quota in status proposed.
func NewBuyBoxQuota(code string, title string) *BuyBoxQuota {
	return &BuyBoxQuota{
		Code:       code,
		Title:      title,
		Locale:     "",
		Checksum:   "",
		GraceDays:  0,
		StartsAt:   0,
		WindowDays: 0,
		Status:     BuyBoxQuotaStatusProposed,
	}
}

// BuyBoxQuotaRule is a rule a buy box quota must pass. Check returns its problems, or none.
type BuyBoxQuotaRule interface {
	Check(item *BuyBoxQuota) []string
}

type BuyBoxQuotaRequiredChecksumRule struct {
	Message string
}

var _ BuyBoxQuotaRule = (*BuyBoxQuotaRequiredChecksumRule)(nil)

func (b *BuyBoxQuotaRequiredChecksumRule) Check(item *BuyBoxQuota) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxQuotaRequiredLocaleRule struct {
	Message string
}

var _ BuyBoxQuotaRule = (*BuyBoxQuotaRequiredLocaleRule)(nil)

func (b *BuyBoxQuotaRequiredLocaleRule) Check(item *BuyBoxQuota) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxQuotaLocaleLengthRule struct {
	MaxLength int
}

var _ BuyBoxQuotaRule = (*BuyBoxQuotaLocaleLengthRule)(nil)

func (b *BuyBoxQuotaLocaleLengthRule) Check(item *BuyBoxQuota) []string {
	size := len(item.Locale)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxQuotaStartsAtRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxQuotaRule = (*BuyBoxQuotaStartsAtRangeRule)(nil)

func (b *BuyBoxQuotaStartsAtRangeRule) Check(item *BuyBoxQuota) []string {
	value := item.StartsAt
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxQuotaGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ BuyBoxQuotaRule = (*BuyBoxQuotaGraceDaysRangeRule)(nil)

func (b *BuyBoxQuotaGraceDaysRangeRule) Check(item *BuyBoxQuota) []string {
	value := item.GraceDays
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BuyBoxQuotaValidator runs every rule of a buy box quota.
type BuyBoxQuotaValidator struct {
	Rules []BuyBoxQuotaRule
}

func (b *BuyBoxQuotaValidator) Validate(item *BuyBoxQuota) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxQuotaValidator) RequireValid(item *BuyBoxQuota) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxQuotaValidator) ValidateAll(items []*BuyBoxQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxQuotaValidator() *BuyBoxQuotaValidator {
	return &BuyBoxQuotaValidator{
		Rules: []BuyBoxQuotaRule{
			&BuyBoxQuotaRequiredChecksumRule{Message: "buy box quota needs a value"},
			&BuyBoxQuotaRequiredLocaleRule{Message: "buy box quota needs an entry"},
			&BuyBoxQuotaLocaleLengthRule{MaxLength: 32},
			&BuyBoxQuotaStartsAtRangeRule{Min: 16, Max: 80},
			&BuyBoxQuotaGraceDaysRangeRule{Min: 32, Max: 1000},
		},
	}
}

// BuyBoxQuotaModifier is one step of the buy box quota calculation.
type BuyBoxQuotaModifier interface {
	Describe() string
	Adjust(item *BuyBoxQuota, value float64) float64
}

type BuyBoxQuotaGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxQuotaModifier = (*BuyBoxQuotaGraceDaysOffsetAdjuster)(nil)

func (b *BuyBoxQuotaGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", b.Weight)
}

func (b *BuyBoxQuotaGraceDaysOffsetAdjuster) Adjust(item *BuyBoxQuota, value float64) float64 {
	return value + float64(item.GraceDays)*b.Weight
}

type CapBuyBoxQuotaAdjuster struct {
	Cap float64
}

var _ BuyBoxQuotaModifier = (*CapBuyBoxQuotaAdjuster)(nil)

func (c *CapBuyBoxQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxQuotaAdjuster) Adjust(item *BuyBoxQuota, value float64) float64 {
	return min(value, c.Cap)
}

type TieredBuyBoxQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxQuotaModifier = (*TieredBuyBoxQuotaAdjuster)(nil)

func (tbbqa *TieredBuyBoxQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbqa.Bounds))
}

func (tbbqa *TieredBuyBoxQuotaAdjuster) Adjust(item *BuyBoxQuota, value float64) float64 {
	for index := range len(tbbqa.Bounds) {
		if value <= tbbqa.Bounds[index] && index < len(tbbqa.Rates) {
			return value * tbbqa.Rates[index]
		}
	}
	return value
}

// BuyBoxQuotaEngine runs the buy box quota steps in order and keeps a trace of each.
type BuyBoxQuotaEngine struct {
	Steps   []BuyBoxQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxQuotaEngine) Run(item *BuyBoxQuota) float64 {
	current := item.NetLoad()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BuyBoxQuotaEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxQuotaEngine) EvaluateAll(items []*BuyBoxQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBuyBoxQuotaEngine() *BuyBoxQuotaEngine {
	return &BuyBoxQuotaEngine{
		Steps: []BuyBoxQuotaModifier{
			&BuyBoxQuotaGraceDaysOffsetAdjuster{Weight: 1.38},
			&CapBuyBoxQuotaAdjuster{Cap: 29925.0},
			&TieredBuyBoxQuotaAdjuster{
				Bounds: []float64{607.0, 1467.0, 3379.0, 7204.0},
				Rates:  []float64{1.07, 1.04, 1.19, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 63549.1,
	}
}

// BuyBoxQuotaView how screens and exports show a buy box quota.
type BuyBoxQuotaView struct {
	Code           string
	TitleText      string
	Locale         string
	Checksum       string
	GraceDays      string
	StartsAtText   string
	WindowDaysText string
	StatusLabel    string
}

func ToBuyBoxQuotaView(item *BuyBoxQuota) *BuyBoxQuotaView {
	return &BuyBoxQuotaView{
		Code:           text.Truncate(item.Code, 80),
		TitleText:      text.Truncate(item.Title, 120),
		Locale:         text.Truncate(item.Locale, 40),
		Checksum:       item.Checksum,
		GraceDays:      strconv.Itoa(item.GraceDays),
		StartsAtText:   strconv.Itoa(item.StartsAt),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxQuotaViews(items []*BuyBoxQuota) []*BuyBoxQuotaView {
	views := []*BuyBoxQuotaView{}
	for _, item := range items {
		views = append(views, ToBuyBoxQuotaView(item))
	}
	return views
}

func SumBuyBoxQuotaView(view *BuyBoxQuotaView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedStartsAt) + float64(parsedWindowDays), nil
}

// BuyBoxQuotaReport totals of buy box quotas by locale.
type BuyBoxQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxQuotaReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBuyBoxQuotaReport(title string, items []*BuyBoxQuota, clockValue clock.Clock) *BuyBoxQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &BuyBoxQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxQuotaBudgetFit counts how many amounts fit in a budget of 8909.0, in order.
func BuyBoxQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8909.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBuyBoxQuota names the band a buy box quota score falls in.
func ClassifyBuyBoxQuota(score float64) string {
	if score < 25.3 {
		return "low"
	}
	if score < 58.8 {
		return "high"
	}
	if score < 59.1 {
		return "watch"
	}
	return "minimal"
}

// NormalizeBuyBoxQuotaCode puts a buy box quota code in its canonical BBQ- form.
func NormalizeBuyBoxQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBQ-") {
		return clean
	}
	return fmt.Sprintf("BBQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BuyBoxQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
