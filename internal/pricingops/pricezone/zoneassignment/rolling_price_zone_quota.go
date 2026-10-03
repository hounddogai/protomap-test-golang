package zoneassignment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingPriceZoneQuotaStatus where a rolling price zone quota is in its life cycle.
type RollingPriceZoneQuotaStatus string

const (
	RollingPriceZoneQuotaStatusPlanned    RollingPriceZoneQuotaStatus = "planned"
	RollingPriceZoneQuotaStatusScheduled  RollingPriceZoneQuotaStatus = "scheduled"
	RollingPriceZoneQuotaStatusInProgress RollingPriceZoneQuotaStatus = "in_progress"
	RollingPriceZoneQuotaStatusCompleted  RollingPriceZoneQuotaStatus = "completed"
	RollingPriceZoneQuotaStatusCancelled  RollingPriceZoneQuotaStatus = "cancelled"
)

// RollingPriceZoneQuota is a rolling price zone quota as the price zone team keeps it.
type RollingPriceZoneQuota struct {
	Code       string
	Label      string
	Name       string
	Tags       []string
	MarginRate float64
	Status     RollingPriceZoneQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingPriceZoneQuota) IsTerminal() bool {
	switch r.Status {
	case RollingPriceZoneQuotaStatusCancelled:
		return true
	}
	return false
}

func (r *RollingPriceZoneQuota) CanMoveTo(next RollingPriceZoneQuotaStatus) bool {
	switch r.Status {
	case RollingPriceZoneQuotaStatusPlanned:
		switch next {
		case RollingPriceZoneQuotaStatusCompleted, RollingPriceZoneQuotaStatusCancelled:
			return true
		}
		return false
	case RollingPriceZoneQuotaStatusScheduled:
		switch next {
		case RollingPriceZoneQuotaStatusInProgress, RollingPriceZoneQuotaStatusCompleted:
			return true
		}
		return false
	case RollingPriceZoneQuotaStatusInProgress:
		switch next {
		case RollingPriceZoneQuotaStatusCompleted, RollingPriceZoneQuotaStatusCancelled:
			return true
		}
		return false
	case RollingPriceZoneQuotaStatusCompleted:
		return next == RollingPriceZoneQuotaStatusCancelled
	}
	return false
}

func (r *RollingPriceZoneQuota) MoveTo(next RollingPriceZoneQuotaStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling price zone quota %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingPriceZoneQuota) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RollingPriceZoneQuota) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingPriceZoneQuota) MeasuredValue() float64 {
	return r.MarginRate
}

func (r *RollingPriceZoneQuota) Copy() *RollingPriceZoneQuota {
	return &RollingPriceZoneQuota{
		Code:       r.Code,
		Label:      r.Label,
		Name:       r.Name,
		Tags:       r.Tags,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *RollingPriceZoneQuota) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingPriceZoneQuota starts a rolling price zone quota in status planned.
func NewRollingPriceZoneQuota(code string, label string) *RollingPriceZoneQuota {
	return &RollingPriceZoneQuota{
		Code:       code,
		Label:      label,
		Name:       "",
		Tags:       []string{},
		MarginRate: 0.0,
		Status:     RollingPriceZoneQuotaStatusPlanned,
	}
}

// RollingPriceZoneQuotaRule is a rule a rolling price zone quota must pass. Check returns its problems, or
// none.
type RollingPriceZoneQuotaRule interface {
	Check(item *RollingPriceZoneQuota) []string
}

type RollingPriceZoneQuotaNameLengthRule struct {
	MaxLength int
}

var _ RollingPriceZoneQuotaRule = (*RollingPriceZoneQuotaNameLengthRule)(nil)

func (r *RollingPriceZoneQuotaNameLengthRule) Check(item *RollingPriceZoneQuota) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingPriceZoneQuotaAllowedNameRule struct {
	Allowed []string
}

var _ RollingPriceZoneQuotaRule = (*RollingPriceZoneQuotaAllowedNameRule)(nil)

func (r *RollingPriceZoneQuotaAllowedNameRule) Check(item *RollingPriceZoneQuota) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type RollingPriceZoneQuotaRequiredNameRule struct {
	Message string
}

var _ RollingPriceZoneQuotaRule = (*RollingPriceZoneQuotaRequiredNameRule)(nil)

func (r *RollingPriceZoneQuotaRequiredNameRule) Check(item *RollingPriceZoneQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPriceZoneQuotaTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RollingPriceZoneQuotaRule = (*RollingPriceZoneQuotaTagsLimitRule)(nil)

func (r *RollingPriceZoneQuotaTagsLimitRule) Check(item *RollingPriceZoneQuota) []string {
	problems := []string{}
	if len(item.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), r.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type RollingPriceZoneQuotaCodeLengthRule struct {
	MaxLength int
}

var _ RollingPriceZoneQuotaRule = (*RollingPriceZoneQuotaCodeLengthRule)(nil)

func (r *RollingPriceZoneQuotaCodeLengthRule) Check(item *RollingPriceZoneQuota) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingPriceZoneQuotaValidator runs every rule of a rolling price zone quota.
type RollingPriceZoneQuotaValidator struct {
	Rules []RollingPriceZoneQuotaRule
}

func (r *RollingPriceZoneQuotaValidator) Validate(item *RollingPriceZoneQuota) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingPriceZoneQuotaValidator) RequireValid(item *RollingPriceZoneQuota) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingPriceZoneQuotaValidator) ValidateAll(items []*RollingPriceZoneQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingPriceZoneQuotaValidator() *RollingPriceZoneQuotaValidator {
	return &RollingPriceZoneQuotaValidator{
		Rules: []RollingPriceZoneQuotaRule{
			&RollingPriceZoneQuotaNameLengthRule{MaxLength: 64},
			&RollingPriceZoneQuotaAllowedNameRule{Allowed: []string{"weighted"}},
			&RollingPriceZoneQuotaRequiredNameRule{Message: "rolling price zone quota needs a value"},
			&RollingPriceZoneQuotaTagsLimitRule{MaxCount: 16, Banned: []string{"tiered", "default"}},
			&RollingPriceZoneQuotaCodeLengthRule{MaxLength: 255},
		},
	}
}

// RollingPriceZoneQuotaAdjuster is one step of the rolling price zone quota calculation.
type RollingPriceZoneQuotaAdjuster interface {
	Describe() string
	Adjust(item *RollingPriceZoneQuota, value float64) float64
}

type CapRollingPriceZoneQuotaAdjuster struct {
	Cap float64
}

var _ RollingPriceZoneQuotaAdjuster = (*CapRollingPriceZoneQuotaAdjuster)(nil)

func (c *CapRollingPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingPriceZoneQuotaAdjuster) Adjust(item *RollingPriceZoneQuota, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRollingPriceZoneQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingPriceZoneQuotaAdjuster = (*TieredRollingPriceZoneQuotaAdjuster)(nil)

func (trpzqa *TieredRollingPriceZoneQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trpzqa.Bounds))
}

func (trpzqa *TieredRollingPriceZoneQuotaAdjuster) Adjust(item *RollingPriceZoneQuota, value float64) float64 {
	for index := range len(trpzqa.Bounds) {
		if value <= trpzqa.Bounds[index] && index < len(trpzqa.Rates) {
			return value * trpzqa.Rates[index]
		}
	}
	return value
}

type RollingPriceZoneQuotaMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ RollingPriceZoneQuotaAdjuster = (*RollingPriceZoneQuotaMarginRateOffsetAdjuster)(nil)

func (r *RollingPriceZoneQuotaMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", r.Weight)
}

func (r *RollingPriceZoneQuotaMarginRateOffsetAdjuster) Adjust(item *RollingPriceZoneQuota, value float64) float64 {
	return value + item.MarginRate*r.Weight
}

// RollingPriceZoneQuotaEngine runs the rolling price zone quota steps in order and keeps a trace of each.
type RollingPriceZoneQuotaEngine struct {
	Steps   []RollingPriceZoneQuotaAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingPriceZoneQuotaEngine) Evaluate(item *RollingPriceZoneQuota) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingPriceZoneQuotaEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingPriceZoneQuotaEngine) EvaluateAll(items []*RollingPriceZoneQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingPriceZoneQuotaEngine() *RollingPriceZoneQuotaEngine {
	return &RollingPriceZoneQuotaEngine{
		Steps: []RollingPriceZoneQuotaAdjuster{
			&CapRollingPriceZoneQuotaAdjuster{Cap: 5781.0},
			&TieredRollingPriceZoneQuotaAdjuster{
				Bounds: []float64{1555.0, 2057.0, 6360.0, 9527.0},
				Rates:  []float64{1.18, 1.11, 1.12, 1.06},
			},
			&RollingPriceZoneQuotaMarginRateOffsetAdjuster{Weight: 0.46},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 67850.7,
	}
}

// RollingPriceZoneQuotaView how screens and exports show a rolling price zone quota.
type RollingPriceZoneQuotaView struct {
	Code        string
	Label       string
	Name        string
	MarginRate  string
	StatusLabel string
}

func ToRollingPriceZoneQuotaView(item *RollingPriceZoneQuota) *RollingPriceZoneQuotaView {
	return &RollingPriceZoneQuotaView{
		Code:        item.Code,
		Label:       item.Label,
		Name:        text.Truncate(item.Name, 40),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingPriceZoneQuotaViews(items []*RollingPriceZoneQuota) []*RollingPriceZoneQuotaView {
	views := []*RollingPriceZoneQuotaView{}
	for _, item := range items {
		views = append(views, ToRollingPriceZoneQuotaView(item))
	}
	return views
}

func SumRollingPriceZoneQuotaView(view *RollingPriceZoneQuotaView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedMarginRate, nil
}

// RollingPriceZoneQuotaReport totals of rolling price zone quotas by label.
type RollingPriceZoneQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingPriceZoneQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingPriceZoneQuotaReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingPriceZoneQuotaReport(title string, items []*RollingPriceZoneQuota, clockValue clock.Clock) *RollingPriceZoneQuotaReport {
	groups := collections.GroupBy(items, func(entry *RollingPriceZoneQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingPriceZoneQuota) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingPriceZoneQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRollingPriceZoneQuotaCode puts a rolling price zone quota code in its canonical RPZQ- form.
func NormalizeRollingPriceZoneQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RPZQ-") {
		return clean
	}
	return fmt.Sprintf("RPZQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RollingPriceZoneQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRollingPriceZoneQuota runs the default retry policy against a probe that succeeds late.
func ProbeRollingPriceZoneQuota() int {
	policy := retry.DefaultPolicy("rolling-price-zone-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RollingPriceZoneQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
