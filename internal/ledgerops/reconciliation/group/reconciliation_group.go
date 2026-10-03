// Package group holds the reconciliation group records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
package group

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationGroupStatus where a reconciliation group is in its life cycle.
type ReconciliationGroupStatus string

const (
	ReconciliationGroupStatusIdle     ReconciliationGroupStatus = "idle"
	ReconciliationGroupStatusWarming  ReconciliationGroupStatus = "warming"
	ReconciliationGroupStatusReady    ReconciliationGroupStatus = "ready"
	ReconciliationGroupStatusDraining ReconciliationGroupStatus = "draining"
	ReconciliationGroupStatusStopped  ReconciliationGroupStatus = "stopped"
)

// ReconciliationGroup is the record of a reconciliation group and its current status.
type ReconciliationGroup struct {
	Code     string
	Label    string
	Region   string
	Brand    string
	Summary  string
	Quantity int
	Status   ReconciliationGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationGroup) IsTerminal() bool {
	switch r.Status {
	case ReconciliationGroupStatusStopped:
		return true
	}
	return false
}

func (r *ReconciliationGroup) CanMoveTo(next ReconciliationGroupStatus) bool {
	switch r.Status {
	case ReconciliationGroupStatusIdle:
		switch next {
		case ReconciliationGroupStatusWarming:
			return true
		}
		return false
	case ReconciliationGroupStatusWarming:
		switch next {
		case ReconciliationGroupStatusDraining, ReconciliationGroupStatusStopped:
			return true
		}
		return false
	case ReconciliationGroupStatusReady:
		switch next {
		case ReconciliationGroupStatusDraining:
			return true
		}
		return false
	case ReconciliationGroupStatusDraining:
		switch next {
		case ReconciliationGroupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationGroup) MoveTo(next ReconciliationGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationGroup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *ReconciliationGroup) MeasuredValue() float64 {
	return float64(r.Quantity)
}

func (r *ReconciliationGroup) Copy() *ReconciliationGroup {
	return &ReconciliationGroup{
		Code:     r.Code,
		Label:    r.Label,
		Region:   r.Region,
		Brand:    r.Brand,
		Summary:  r.Summary,
		Quantity: r.Quantity,
		Status:   r.Status,
	}
}

func (r *ReconciliationGroup) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewReconciliationGroup starts a reconciliation group in status idle.
func NewReconciliationGroup(code string, label string) *ReconciliationGroup {
	return &ReconciliationGroup{
		Code:     code,
		Label:    label,
		Region:   "",
		Brand:    "",
		Summary:  "",
		Quantity: 0,
		Status:   ReconciliationGroupStatusIdle,
	}
}

// ReconciliationGroupRule is a rule a reconciliation group must pass. Check returns its problems, or none.
type ReconciliationGroupRule interface {
	Check(item *ReconciliationGroup) []string
}

type ReconciliationGroupQuantityRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationGroupRule = (*ReconciliationGroupQuantityRangeRule)(nil)

func (r *ReconciliationGroupQuantityRangeRule) Check(item *ReconciliationGroup) []string {
	value := item.Quantity
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationGroupLabelLengthRule struct {
	MaxLength int
}

var _ ReconciliationGroupRule = (*ReconciliationGroupLabelLengthRule)(nil)

func (r *ReconciliationGroupLabelLengthRule) Check(item *ReconciliationGroup) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationGroupRegionLengthRule struct {
	MaxLength int
}

var _ ReconciliationGroupRule = (*ReconciliationGroupRegionLengthRule)(nil)

func (r *ReconciliationGroupRegionLengthRule) Check(item *ReconciliationGroup) []string {
	size := len(item.Region)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationGroupBrandLengthRule struct {
	MaxLength int
}

var _ ReconciliationGroupRule = (*ReconciliationGroupBrandLengthRule)(nil)

func (r *ReconciliationGroupBrandLengthRule) Check(item *ReconciliationGroup) []string {
	size := len(item.Brand)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationGroupValidator runs every rule of a reconciliation group.
type ReconciliationGroupValidator struct {
	Rules []ReconciliationGroupRule
}

func (r *ReconciliationGroupValidator) Validate(item *ReconciliationGroup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationGroupValidator) RequireValid(item *ReconciliationGroup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationGroupValidator) ValidateAll(items []*ReconciliationGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationGroupValidator() *ReconciliationGroupValidator {
	return &ReconciliationGroupValidator{
		Rules: []ReconciliationGroupRule{
			&ReconciliationGroupQuantityRangeRule{Min: 80, Max: 1000},
			&ReconciliationGroupLabelLengthRule{MaxLength: 32},
			&ReconciliationGroupRegionLengthRule{MaxLength: 16},
			&ReconciliationGroupBrandLengthRule{MaxLength: 64},
		},
	}
}

// ReconciliationGroupAdjuster is one step of the reconciliation group calculation.
type ReconciliationGroupAdjuster interface {
	Describe() string
	Adjust(item *ReconciliationGroup, value float64) float64
}

type FlaggedReconciliationGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationGroupAdjuster = (*FlaggedReconciliationGroupAdjuster)(nil)

func (f *FlaggedReconciliationGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationGroupAdjuster) Adjust(item *ReconciliationGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapReconciliationGroupAdjuster struct {
	Cap float64
}

var _ ReconciliationGroupAdjuster = (*CapReconciliationGroupAdjuster)(nil)

func (c *CapReconciliationGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationGroupAdjuster) Adjust(item *ReconciliationGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingReconciliationGroupAdjuster struct {
	Step float64
}

var _ ReconciliationGroupAdjuster = (*RoundingReconciliationGroupAdjuster)(nil)

func (r *RoundingReconciliationGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationGroupAdjuster) Adjust(item *ReconciliationGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumReconciliationGroupAdjuster struct {
	Minimum float64
}

var _ ReconciliationGroupAdjuster = (*MinimumReconciliationGroupAdjuster)(nil)

func (m *MinimumReconciliationGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationGroupAdjuster) Adjust(item *ReconciliationGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ReconciliationGroupQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationGroupAdjuster = (*ReconciliationGroupQuantityOffsetAdjuster)(nil)

func (r *ReconciliationGroupQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", r.Weight)
}

func (r *ReconciliationGroupQuantityOffsetAdjuster) Adjust(item *ReconciliationGroup, value float64) float64 {
	return value + float64(item.Quantity)*r.Weight
}

type PercentReconciliationGroupAdjuster struct {
	Percent float64
}

var _ ReconciliationGroupAdjuster = (*PercentReconciliationGroupAdjuster)(nil)

func (p *PercentReconciliationGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationGroupAdjuster) Adjust(item *ReconciliationGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ReconciliationGroupEngine runs the reconciliation group steps in order and keeps a trace of each.
type ReconciliationGroupEngine struct {
	Steps   []ReconciliationGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationGroupEngine) Run(item *ReconciliationGroup) float64 {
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

func (r *ReconciliationGroupEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationGroupEngine) EvaluateAll(items []*ReconciliationGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultReconciliationGroupEngine(flagsValue *flags.Registry) *ReconciliationGroupEngine {
	return &ReconciliationGroupEngine{
		Steps: []ReconciliationGroupAdjuster{
			&FlaggedReconciliationGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-group-lenient",
				Percent: -7.6,
			},
			&CapReconciliationGroupAdjuster{Cap: 20526.0},
			&RoundingReconciliationGroupAdjuster{Step: 5.0},
			&MinimumReconciliationGroupAdjuster{Minimum: 11.5},
			&ReconciliationGroupQuantityOffsetAdjuster{Weight: 1.79},
			&PercentReconciliationGroupAdjuster{Percent: -12.7},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 71219.6,
	}
}

// ReconciliationGroupReport totals of reconciliation groups by region.
type ReconciliationGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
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

func BuildReconciliationGroupReport(title string, items []*ReconciliationGroup, clockValue clock.Clock) *ReconciliationGroupReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationGroup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationGroupBudgetFit counts how many amounts fit in a budget of 75645.0, in order.
func ReconciliationGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75645.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ReconciliationGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyReconciliationGroup names the band a reconciliation group score falls in.
func ClassifyReconciliationGroup(score float64) string {
	if score < 13.6 {
		return "watch"
	}
	if score < 72.2 {
		return "elevated"
	}
	return "ok"
}
