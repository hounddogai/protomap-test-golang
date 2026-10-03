// Package adjustment holds the fallback commission adjustment records of marketplace's commission work, and
// the rules, stores, and calculations around them.
package adjustment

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

// FallbackCommissionAdjustmentStatus where a fallback commission adjustment is in its life cycle.
type FallbackCommissionAdjustmentStatus string

const (
	FallbackCommissionAdjustmentStatusProposed  FallbackCommissionAdjustmentStatus = "proposed"
	FallbackCommissionAdjustmentStatusApproved  FallbackCommissionAdjustmentStatus = "approved"
	FallbackCommissionAdjustmentStatusRejected  FallbackCommissionAdjustmentStatus = "rejected"
	FallbackCommissionAdjustmentStatusWithdrawn FallbackCommissionAdjustmentStatus = "withdrawn"
)

// FallbackCommissionAdjustment is the record of a fallback commission adjustment and its current status.
type FallbackCommissionAdjustment struct {
	Code            string
	Name            string
	Score           float64
	Segment         string
	Ceiling         float64
	SKU             string
	Capacity        int
	DurationMinutes int
	Source          string
	Sequence        int
	Threshold       float64
	Status          FallbackCommissionAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackCommissionAdjustment) IsTerminal() bool {
	switch f.Status {
	case FallbackCommissionAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackCommissionAdjustment) CanMoveTo(next FallbackCommissionAdjustmentStatus) bool {
	switch f.Status {
	case FallbackCommissionAdjustmentStatusProposed:
		return next == FallbackCommissionAdjustmentStatusRejected
	case FallbackCommissionAdjustmentStatusApproved:
		return next == FallbackCommissionAdjustmentStatusWithdrawn
	case FallbackCommissionAdjustmentStatusRejected:
		return next == FallbackCommissionAdjustmentStatusWithdrawn
	}
	return false
}

func (f *FallbackCommissionAdjustment) MoveTo(next FallbackCommissionAdjustmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback commission adjustment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackCommissionAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FallbackCommissionAdjustment) ProjectedVolume() float64 {
	return math.Round(f.Ceiling*f.Threshold*100) / 100
}

func (f *FallbackCommissionAdjustment) Copy() *FallbackCommissionAdjustment {
	return &FallbackCommissionAdjustment{
		Code:            f.Code,
		Name:            f.Name,
		Score:           f.Score,
		Segment:         f.Segment,
		Ceiling:         f.Ceiling,
		SKU:             f.SKU,
		Capacity:        f.Capacity,
		DurationMinutes: f.DurationMinutes,
		Source:          f.Source,
		Sequence:        f.Sequence,
		Threshold:       f.Threshold,
		Status:          f.Status,
	}
}

func (f *FallbackCommissionAdjustment) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackCommissionAdjustment starts a fallback commission adjustment in status proposed.
func NewFallbackCommissionAdjustment(code string, name string) *FallbackCommissionAdjustment {
	return &FallbackCommissionAdjustment{
		Code:            code,
		Name:            name,
		Score:           0.0,
		Segment:         "",
		Ceiling:         0.0,
		SKU:             "",
		Capacity:        0,
		DurationMinutes: 0,
		Source:          "",
		Sequence:        0,
		Threshold:       0.0,
		Status:          FallbackCommissionAdjustmentStatusProposed,
	}
}

// FallbackCommissionAdjustmentRule is a rule a fallback commission adjustment must pass. Check returns its
// problems, or none.
type FallbackCommissionAdjustmentRule interface {
	Check(item *FallbackCommissionAdjustment) []string
}

type FallbackCommissionAdjustmentRequiredNameRule struct {
	Message string
}

var _ FallbackCommissionAdjustmentRule = (*FallbackCommissionAdjustmentRequiredNameRule)(nil)

func (f *FallbackCommissionAdjustmentRequiredNameRule) Check(item *FallbackCommissionAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackCommissionAdjustmentRequiredSKURule struct {
	Message string
}

var _ FallbackCommissionAdjustmentRule = (*FallbackCommissionAdjustmentRequiredSKURule)(nil)

func (f *FallbackCommissionAdjustmentRequiredSKURule) Check(item *FallbackCommissionAdjustment) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackCommissionAdjustmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackCommissionAdjustmentRule = (*FallbackCommissionAdjustmentScoreRangeRule)(nil)

func (f *FallbackCommissionAdjustmentScoreRangeRule) Check(item *FallbackCommissionAdjustment) []string {
	value := item.Score
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackCommissionAdjustmentRequiredCodeRule struct {
	Message string
}

var _ FallbackCommissionAdjustmentRule = (*FallbackCommissionAdjustmentRequiredCodeRule)(nil)

func (f *FallbackCommissionAdjustmentRequiredCodeRule) Check(item *FallbackCommissionAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackCommissionAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ FallbackCommissionAdjustmentRule = (*FallbackCommissionAdjustmentNameLengthRule)(nil)

func (f *FallbackCommissionAdjustmentNameLengthRule) Check(item *FallbackCommissionAdjustment) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackCommissionAdjustmentSKULengthRule struct {
	MaxLength int
}

var _ FallbackCommissionAdjustmentRule = (*FallbackCommissionAdjustmentSKULengthRule)(nil)

func (f *FallbackCommissionAdjustmentSKULengthRule) Check(item *FallbackCommissionAdjustment) []string {
	size := len(item.SKU)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackCommissionAdjustmentValidator runs every rule of a fallback commission adjustment.
type FallbackCommissionAdjustmentValidator struct {
	Rules []FallbackCommissionAdjustmentRule
}

func (f *FallbackCommissionAdjustmentValidator) Validate(item *FallbackCommissionAdjustment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackCommissionAdjustmentValidator) RequireValid(item *FallbackCommissionAdjustment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackCommissionAdjustmentValidator) ValidateAll(items []*FallbackCommissionAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackCommissionAdjustmentValidator() *FallbackCommissionAdjustmentValidator {
	return &FallbackCommissionAdjustmentValidator{
		Rules: []FallbackCommissionAdjustmentRule{
			&FallbackCommissionAdjustmentRequiredNameRule{
				Message: "fallback commission adjustment needs this field",
			},
			&FallbackCommissionAdjustmentRequiredSKURule{
				Message: "fallback commission adjustment needs an entry",
			},
			&FallbackCommissionAdjustmentScoreRangeRule{Min: 6.8, Max: 307.6},
			&FallbackCommissionAdjustmentRequiredCodeRule{
				Message: "fallback commission adjustment needs a value",
			},
			&FallbackCommissionAdjustmentNameLengthRule{MaxLength: 255},
			&FallbackCommissionAdjustmentSKULengthRule{MaxLength: 16},
		},
	}
}

// FallbackCommissionAdjustmentStep is one step of the fallback commission adjustment calculation.
type FallbackCommissionAdjustmentStep interface {
	Describe() string
	Adjust(item *FallbackCommissionAdjustment, value float64) float64
}

type MinimumFallbackCommissionAdjustmentAdjuster struct {
	Minimum float64
}

var _ FallbackCommissionAdjustmentStep = (*MinimumFallbackCommissionAdjustmentAdjuster)(nil)

func (m *MinimumFallbackCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackCommissionAdjustmentAdjuster) Adjust(item *FallbackCommissionAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingFallbackCommissionAdjustmentAdjuster struct {
	Step float64
}

var _ FallbackCommissionAdjustmentStep = (*RoundingFallbackCommissionAdjustmentAdjuster)(nil)

func (r *RoundingFallbackCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackCommissionAdjustmentAdjuster) Adjust(item *FallbackCommissionAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FallbackCommissionAdjustmentThresholdOffsetAdjuster struct {
	Weight float64
}

var _ FallbackCommissionAdjustmentStep = (*FallbackCommissionAdjustmentThresholdOffsetAdjuster)(nil)

func (f *FallbackCommissionAdjustmentThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", f.Weight)
}

func (f *FallbackCommissionAdjustmentThresholdOffsetAdjuster) Adjust(item *FallbackCommissionAdjustment, value float64) float64 {
	return value + item.Threshold*f.Weight
}

type SegmentFallbackCommissionAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ FallbackCommissionAdjustmentStep = (*SegmentFallbackCommissionAdjustmentAdjuster)(nil)

func (s *SegmentFallbackCommissionAdjustmentAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentFallbackCommissionAdjustmentAdjuster) Adjust(item *FallbackCommissionAdjustment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FallbackCommissionAdjustmentEngine runs the fallback commission adjustment steps in order and keeps a trace
// of each.
type FallbackCommissionAdjustmentEngine struct {
	Steps   []FallbackCommissionAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackCommissionAdjustmentEngine) Run(item *FallbackCommissionAdjustment) float64 {
	current := item.ProjectedVolume()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackCommissionAdjustmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackCommissionAdjustmentEngine) EvaluateAll(items []*FallbackCommissionAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackCommissionAdjustmentEngine() *FallbackCommissionAdjustmentEngine {
	return &FallbackCommissionAdjustmentEngine{
		Steps: []FallbackCommissionAdjustmentStep{
			&MinimumFallbackCommissionAdjustmentAdjuster{Minimum: 27.7},
			&RoundingFallbackCommissionAdjustmentAdjuster{Step: 5.0},
			&FallbackCommissionAdjustmentThresholdOffsetAdjuster{Weight: 0.36},
			&SegmentFallbackCommissionAdjustmentAdjuster{
				Factors: map[string]float64{"west": 0.88, "north": 1.29, "central": 1.33},
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 44597.2,
	}
}

// FallbackCommissionAdjustmentReport totals of fallback commission adjustments by segment.
type FallbackCommissionAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackCommissionAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackCommissionAdjustmentReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackCommissionAdjustmentReport(title string, items []*FallbackCommissionAdjustment, clockValue clock.Clock) *FallbackCommissionAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &FallbackCommissionAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func FallbackCommissionAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeFallbackCommissionAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeFallbackCommissionAdjustment() int {
	policy := retry.DefaultPolicy("fallback-commission-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
