package handoverschedule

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

// HandoverSummaryStatus where a handover summary is in its life cycle.
type HandoverSummaryStatus string

const (
	HandoverSummaryStatusPlanned    HandoverSummaryStatus = "planned"
	HandoverSummaryStatusScheduled  HandoverSummaryStatus = "scheduled"
	HandoverSummaryStatusInProgress HandoverSummaryStatus = "in_progress"
	HandoverSummaryStatusCompleted  HandoverSummaryStatus = "completed"
	HandoverSummaryStatusCancelled  HandoverSummaryStatus = "cancelled"
)

// HandoverSummary is a handover summary as the handover team keeps it.
type HandoverSummary struct {
	Code            string
	Label           string
	DurationMinutes int
	Minimum         float64
	TaxCode         string
	Attempts        int
	ExternalRef     string
	Category        string
	Status          HandoverSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverSummary) IsTerminal() bool {
	switch h.Status {
	case HandoverSummaryStatusCancelled:
		return true
	}
	return false
}

func (h *HandoverSummary) CanMoveTo(next HandoverSummaryStatus) bool {
	switch h.Status {
	case HandoverSummaryStatusPlanned:
		return next == HandoverSummaryStatusScheduled || next == HandoverSummaryStatusCancelled
	case HandoverSummaryStatusScheduled:
		switch next {
		case HandoverSummaryStatusCancelled:
			return true
		}
		return false
	case HandoverSummaryStatusInProgress:
		return next == HandoverSummaryStatusCompleted || next == HandoverSummaryStatusCancelled
	case HandoverSummaryStatusCompleted:
		switch next {
		case HandoverSummaryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverSummary) MoveTo(next HandoverSummaryStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover summary %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handover summary", h.Code)
}

func (h *HandoverSummary) EffectiveLoad() float64 {
	return math.Round((float64(h.DurationMinutes)+h.Minimum)*100) / 100
}

func (h *HandoverSummary) Copy() *HandoverSummary {
	return &HandoverSummary{
		Code:            h.Code,
		Label:           h.Label,
		DurationMinutes: h.DurationMinutes,
		Minimum:         h.Minimum,
		TaxCode:         h.TaxCode,
		Attempts:        h.Attempts,
		ExternalRef:     h.ExternalRef,
		Category:        h.Category,
		Status:          h.Status,
	}
}

func (h *HandoverSummary) GroupKey() string {
	return text.Normalize(h.Category)
}

// NewHandoverSummary starts a handover summary in status planned.
func NewHandoverSummary(code string, label string) *HandoverSummary {
	return &HandoverSummary{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Minimum:         0.0,
		TaxCode:         "",
		Attempts:        0,
		ExternalRef:     "",
		Category:        "",
		Status:          HandoverSummaryStatusPlanned,
	}
}

// HandoverSummaryRule is a rule a handover summary must pass. Check returns its problems, or none.
type HandoverSummaryRule interface {
	Check(item *HandoverSummary) []string
}

type HandoverSummaryRequiredCodeRule struct {
	Message string
}

var _ HandoverSummaryRule = (*HandoverSummaryRequiredCodeRule)(nil)

func (h *HandoverSummaryRequiredCodeRule) Check(item *HandoverSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverSummaryAttemptsRangeRule struct {
	Min int
	Max int
}

var _ HandoverSummaryRule = (*HandoverSummaryAttemptsRangeRule)(nil)

func (h *HandoverSummaryAttemptsRangeRule) Check(item *HandoverSummary) []string {
	value := item.Attempts
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverSummaryCodePrefixRule struct {
	Prefix string
}

var _ HandoverSummaryRule = (*HandoverSummaryCodePrefixRule)(nil)

func (h *HandoverSummaryCodePrefixRule) Check(item *HandoverSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoverSummaryMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverSummaryRule = (*HandoverSummaryMinimumRangeRule)(nil)

func (h *HandoverSummaryMinimumRangeRule) Check(item *HandoverSummary) []string {
	value := item.Minimum
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverSummaryExternalRefLengthRule struct {
	MaxLength int
}

var _ HandoverSummaryRule = (*HandoverSummaryExternalRefLengthRule)(nil)

func (h *HandoverSummaryExternalRefLengthRule) Check(item *HandoverSummary) []string {
	size := len(item.ExternalRef)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverSummaryLabelLengthRule struct {
	MaxLength int
}

var _ HandoverSummaryRule = (*HandoverSummaryLabelLengthRule)(nil)

func (h *HandoverSummaryLabelLengthRule) Check(item *HandoverSummary) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoverSummaryValidator runs every rule of a handover summary.
type HandoverSummaryValidator struct {
	Rules []HandoverSummaryRule
}

func (h *HandoverSummaryValidator) Validate(item *HandoverSummary) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverSummaryValidator) RequireValid(item *HandoverSummary) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverSummaryValidator) ValidateAll(items []*HandoverSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverSummaryValidator() *HandoverSummaryValidator {
	return &HandoverSummaryValidator{
		Rules: []HandoverSummaryRule{
			&HandoverSummaryRequiredCodeRule{Message: "handover summary needs an entry"},
			&HandoverSummaryAttemptsRangeRule{Min: 64, Max: 255},
			&HandoverSummaryCodePrefixRule{Prefix: "X"},
			&HandoverSummaryMinimumRangeRule{Min: 3.4, Max: 1619.0},
			&HandoverSummaryExternalRefLengthRule{MaxLength: 80},
			&HandoverSummaryLabelLengthRule{MaxLength: 120},
		},
	}
}

// HandoverSummaryModifier is one step of the handover summary calculation.
type HandoverSummaryModifier interface {
	Describe() string
	Adjust(item *HandoverSummary, value float64) float64
}

type TieredHandoverSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverSummaryModifier = (*TieredHandoverSummaryAdjuster)(nil)

func (thsa *TieredHandoverSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thsa.Bounds))
}

func (thsa *TieredHandoverSummaryAdjuster) Adjust(item *HandoverSummary, value float64) float64 {
	for index := range len(thsa.Bounds) {
		if value <= thsa.Bounds[index] && index < len(thsa.Rates) {
			return value * thsa.Rates[index]
		}
	}
	return value
}

type CategoryHandoverSummaryAdjuster struct {
	Factors map[string]float64
}

var _ HandoverSummaryModifier = (*CategoryHandoverSummaryAdjuster)(nil)

func (c *CategoryHandoverSummaryAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryHandoverSummaryAdjuster) Adjust(item *HandoverSummary, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumHandoverSummaryAdjuster struct {
	Minimum float64
}

var _ HandoverSummaryModifier = (*MinimumHandoverSummaryAdjuster)(nil)

func (m *MinimumHandoverSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverSummaryAdjuster) Adjust(item *HandoverSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingHandoverSummaryAdjuster struct {
	Step float64
}

var _ HandoverSummaryModifier = (*RoundingHandoverSummaryAdjuster)(nil)

func (r *RoundingHandoverSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverSummaryAdjuster) Adjust(item *HandoverSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type HandoverSummaryAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ HandoverSummaryModifier = (*HandoverSummaryAttemptsOffsetAdjuster)(nil)

func (h *HandoverSummaryAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", h.Weight)
}

func (h *HandoverSummaryAttemptsOffsetAdjuster) Adjust(item *HandoverSummary, value float64) float64 {
	return value + float64(item.Attempts)*h.Weight
}

type FlaggedHandoverSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverSummaryModifier = (*FlaggedHandoverSummaryAdjuster)(nil)

func (f *FlaggedHandoverSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverSummaryAdjuster) Adjust(item *HandoverSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// HandoverSummaryEngine runs the handover summary steps in order and keeps a trace of each.
type HandoverSummaryEngine struct {
	Steps   []HandoverSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverSummaryEngine) Price(item *HandoverSummary) float64 {
	current := item.EffectiveLoad()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverSummaryEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverSummaryEngine) EvaluateAll(items []*HandoverSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoverSummaryEngine(flagsValue *flags.Registry) *HandoverSummaryEngine {
	return &HandoverSummaryEngine{
		Steps: []HandoverSummaryModifier{
			&TieredHandoverSummaryAdjuster{
				Bounds: []float64{1440.0, 3872.0, 5925.0},
				Rates:  []float64{0.81, 1.09, 0.81},
			},
			&CategoryHandoverSummaryAdjuster{Factors: map[string]float64{"east": 0.79, "central": 1.2}},
			&MinimumHandoverSummaryAdjuster{Minimum: 30.4},
			&RoundingHandoverSummaryAdjuster{Step: 0.05},
			&HandoverSummaryAttemptsOffsetAdjuster{Weight: 1.25},
			&FlaggedHandoverSummaryAdjuster{Flags: flagsValue, Flag: "handover-summary-capped", Percent: -0.5},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 21818.0,
	}
}

// HandoverSummaryReport totals of handover summaries by category.
type HandoverSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverSummaryReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoverSummaryReport(title string, items []*HandoverSummary, clockValue clock.Clock) *HandoverSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &HandoverSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeHandoverSummary runs the default retry policy against a probe that succeeds late.
func ProbeHandoverSummary() int {
	policy := retry.DefaultPolicy("handover-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func HandoverSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func HandoverSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func HandoverSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
