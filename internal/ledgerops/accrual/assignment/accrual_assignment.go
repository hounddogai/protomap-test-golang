// Package assignment holds the accrual assignment records of ledgerops's accrual work, and the rules, stores,
// and calculations around them.
package assignment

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

// AccrualAssignmentStatus where a accrual assignment is in its life cycle.
type AccrualAssignmentStatus string

const (
	AccrualAssignmentStatusOpen     AccrualAssignmentStatus = "open"
	AccrualAssignmentStatusInReview AccrualAssignmentStatus = "in_review"
	AccrualAssignmentStatusResolved AccrualAssignmentStatus = "resolved"
	AccrualAssignmentStatusReopened AccrualAssignmentStatus = "reopened"
	AccrualAssignmentStatusArchived AccrualAssignmentStatus = "archived"
)

// AccrualAssignment is the record of a accrual assignment and its current status.
type AccrualAssignment struct {
	Code            string
	Label           string
	ReorderPoint    int
	Brand           string
	DurationMinutes int
	TaxCode         string
	Margin          float64
	Status          AccrualAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualAssignment) IsTerminal() bool {
	switch a.Status {
	case AccrualAssignmentStatusArchived:
		return true
	}
	return false
}

func (a *AccrualAssignment) CanMoveTo(next AccrualAssignmentStatus) bool {
	switch a.Status {
	case AccrualAssignmentStatusOpen:
		return next == AccrualAssignmentStatusInReview || next == AccrualAssignmentStatusResolved
	case AccrualAssignmentStatusInReview:
		switch next {
		case AccrualAssignmentStatusResolved:
			return true
		}
		return false
	case AccrualAssignmentStatusResolved:
		return next == AccrualAssignmentStatusReopened || next == AccrualAssignmentStatusArchived
	case AccrualAssignmentStatusReopened:
		return next == AccrualAssignmentStatusArchived
	}
	return false
}

func (a *AccrualAssignment) MoveTo(next AccrualAssignmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual assignment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AccrualAssignment) NetTotal() float64 {
	return math.Round((float64(a.ReorderPoint)+a.Margin)*100) / 100
}

func (a *AccrualAssignment) Copy() *AccrualAssignment {
	return &AccrualAssignment{
		Code:            a.Code,
		Label:           a.Label,
		ReorderPoint:    a.ReorderPoint,
		Brand:           a.Brand,
		DurationMinutes: a.DurationMinutes,
		TaxCode:         a.TaxCode,
		Margin:          a.Margin,
		Status:          a.Status,
	}
}

func (a *AccrualAssignment) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualAssignment starts a accrual assignment in status open.
func NewAccrualAssignment(code string, label string) *AccrualAssignment {
	return &AccrualAssignment{
		Code:            code,
		Label:           label,
		ReorderPoint:    0,
		Brand:           "",
		DurationMinutes: 0,
		TaxCode:         "",
		Margin:          0.0,
		Status:          AccrualAssignmentStatusOpen,
	}
}

// AccrualAssignmentRule is a rule a accrual assignment must pass. Check returns its problems, or none.
type AccrualAssignmentRule interface {
	Check(item *AccrualAssignment) []string
}

type AccrualAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ AccrualAssignmentRule = (*AccrualAssignmentCodeLengthRule)(nil)

func (a *AccrualAssignmentCodeLengthRule) Check(item *AccrualAssignment) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualAssignmentCodePrefixRule struct {
	Prefix string
}

var _ AccrualAssignmentRule = (*AccrualAssignmentCodePrefixRule)(nil)

func (a *AccrualAssignmentCodePrefixRule) Check(item *AccrualAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualAssignmentRequiredCodeRule struct {
	Message string
}

var _ AccrualAssignmentRule = (*AccrualAssignmentRequiredCodeRule)(nil)

func (a *AccrualAssignmentRequiredCodeRule) Check(item *AccrualAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualAssignmentDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ AccrualAssignmentRule = (*AccrualAssignmentDurationMinutesRangeRule)(nil)

func (a *AccrualAssignmentDurationMinutesRangeRule) Check(item *AccrualAssignment) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualAssignmentLabelLengthRule struct {
	MaxLength int
}

var _ AccrualAssignmentRule = (*AccrualAssignmentLabelLengthRule)(nil)

func (a *AccrualAssignmentLabelLengthRule) Check(item *AccrualAssignment) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualAssignmentValidator runs every rule of a accrual assignment.
type AccrualAssignmentValidator struct {
	Rules []AccrualAssignmentRule
}

func (a *AccrualAssignmentValidator) Validate(item *AccrualAssignment) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualAssignmentValidator) RequireValid(item *AccrualAssignment) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualAssignmentValidator) ValidateAll(items []*AccrualAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualAssignmentValidator() *AccrualAssignmentValidator {
	return &AccrualAssignmentValidator{
		Rules: []AccrualAssignmentRule{
			&AccrualAssignmentCodeLengthRule{MaxLength: 32},
			&AccrualAssignmentCodePrefixRule{Prefix: "ACM"},
			&AccrualAssignmentRequiredCodeRule{Message: "accrual assignment needs a value"},
			&AccrualAssignmentDurationMinutesRangeRule{Min: 80, Max: 86400},
			&AccrualAssignmentLabelLengthRule{MaxLength: 16},
		},
	}
}

// AccrualAssignmentModifier is one step of the accrual assignment calculation.
type AccrualAssignmentModifier interface {
	Describe() string
	Adjust(item *AccrualAssignment, value float64) float64
}

type AccrualAssignmentMarginOffsetAdjuster struct {
	Weight float64
}

var _ AccrualAssignmentModifier = (*AccrualAssignmentMarginOffsetAdjuster)(nil)

func (a *AccrualAssignmentMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", a.Weight)
}

func (a *AccrualAssignmentMarginOffsetAdjuster) Adjust(item *AccrualAssignment, value float64) float64 {
	return value + item.Margin*a.Weight
}

type RoundingAccrualAssignmentAdjuster struct {
	Step float64
}

var _ AccrualAssignmentModifier = (*RoundingAccrualAssignmentAdjuster)(nil)

func (r *RoundingAccrualAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualAssignmentAdjuster) Adjust(item *AccrualAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredAccrualAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualAssignmentModifier = (*TieredAccrualAssignmentAdjuster)(nil)

func (taaa *TieredAccrualAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taaa.Bounds))
}

func (taaa *TieredAccrualAssignmentAdjuster) Adjust(item *AccrualAssignment, value float64) float64 {
	for index := range len(taaa.Bounds) {
		if value <= taaa.Bounds[index] && index < len(taaa.Rates) {
			return value * taaa.Rates[index]
		}
	}
	return value
}

type CapAccrualAssignmentAdjuster struct {
	Cap float64
}

var _ AccrualAssignmentModifier = (*CapAccrualAssignmentAdjuster)(nil)

func (c *CapAccrualAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualAssignmentAdjuster) Adjust(item *AccrualAssignment, value float64) float64 {
	return min(value, c.Cap)
}

// AccrualAssignmentEngine runs the accrual assignment steps in order and keeps a trace of each.
type AccrualAssignmentEngine struct {
	Steps   []AccrualAssignmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualAssignmentEngine) Compute(item *AccrualAssignment) float64 {
	current := item.NetTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualAssignmentEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualAssignmentEngine) EvaluateAll(items []*AccrualAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualAssignmentEngine() *AccrualAssignmentEngine {
	return &AccrualAssignmentEngine{
		Steps: []AccrualAssignmentModifier{
			&AccrualAssignmentMarginOffsetAdjuster{Weight: 1.26},
			&RoundingAccrualAssignmentAdjuster{Step: 0.1},
			&TieredAccrualAssignmentAdjuster{
				Bounds: []float64{6847.0, 7333.0, 9918.0, 9980.0},
				Rates:  []float64{1.1, 1.14, 1.11, 0.87},
			},
			&CapAccrualAssignmentAdjuster{Cap: 22297.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 1579.7,
	}
}

// AccrualAssignmentReport totals of accrual assignments by label.
type AccrualAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualAssignmentReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualAssignmentReport(title string, items []*AccrualAssignment, clockValue clock.Clock) *AccrualAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &AccrualAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AccrualAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAccrualAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAccrualAssignment names the band a accrual assignment score falls in.
func ClassifyAccrualAssignment(score float64) string {
	if score < 19.5 {
		return "watch"
	}
	if score < 95.2 {
		return "ok"
	}
	return "minimal"
}

// ProbeAccrualAssignment runs the default retry policy against a probe that succeeds late.
func ProbeAccrualAssignment() int {
	policy := retry.DefaultPolicy("accrual-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
