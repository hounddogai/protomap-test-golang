// Package preference holds the task preference records of storeops's task work, and the rules, stores, and
// calculations around them.
package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskPreferenceStatus where a task preference is in its life cycle.
type TaskPreferenceStatus string

const (
	TaskPreferenceStatusPlanned    TaskPreferenceStatus = "planned"
	TaskPreferenceStatusScheduled  TaskPreferenceStatus = "scheduled"
	TaskPreferenceStatusInProgress TaskPreferenceStatus = "in_progress"
	TaskPreferenceStatusCompleted  TaskPreferenceStatus = "completed"
	TaskPreferenceStatusCancelled  TaskPreferenceStatus = "cancelled"
)

// TaskPreference is one task preference, with what the planners need to act on it.
type TaskPreference struct {
	Code       string
	Label      string
	Active     bool
	Aisle      string
	StoreID    string
	Segment    string
	BasketSize int
	Status     TaskPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tp *TaskPreference) IsTerminal() bool {
	switch tp.Status {
	case TaskPreferenceStatusCancelled:
		return true
	}
	return false
}

func (tp *TaskPreference) CanMoveTo(next TaskPreferenceStatus) bool {
	switch tp.Status {
	case TaskPreferenceStatusPlanned:
		return next == TaskPreferenceStatusCancelled
	case TaskPreferenceStatusScheduled:
		return next == TaskPreferenceStatusCompleted
	case TaskPreferenceStatusInProgress:
		switch next {
		case TaskPreferenceStatusCancelled:
			return true
		}
		return false
	case TaskPreferenceStatusCompleted:
		switch next {
		case TaskPreferenceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tp *TaskPreference) MoveTo(next TaskPreferenceStatus) error {
	if !tp.CanMoveTo(next) {
		return fmt.Errorf("task preference %v cannot move from %v to %v", tp.Code, tp.Status, next)
	}
	tp.Status = next
	return nil
}

func (tp *TaskPreference) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", tp.Code, tp.Label)
}

func (tp *TaskPreference) MeasuredValue() float64 {
	return float64(tp.BasketSize)
}

func (tp *TaskPreference) Copy() *TaskPreference {
	return &TaskPreference{
		Code:       tp.Code,
		Label:      tp.Label,
		Active:     tp.Active,
		Aisle:      tp.Aisle,
		StoreID:    tp.StoreID,
		Segment:    tp.Segment,
		BasketSize: tp.BasketSize,
		Status:     tp.Status,
	}
}

func (tp *TaskPreference) GroupKey() string {
	return text.Normalize(tp.Segment)
}

// NewTaskPreference starts a task preference in status planned.
func NewTaskPreference(code string, label string) *TaskPreference {
	return &TaskPreference{
		Code:       code,
		Label:      label,
		Active:     false,
		Aisle:      "",
		StoreID:    "",
		Segment:    "",
		BasketSize: 0,
		Status:     TaskPreferenceStatusPlanned,
	}
}

// TaskPreferenceRule is a rule a task preference must pass. Check returns its problems, or none.
type TaskPreferenceRule interface {
	Check(item *TaskPreference) []string
}

type TaskPreferenceRequiredStoreIDRule struct {
	Message string
}

var _ TaskPreferenceRule = (*TaskPreferenceRequiredStoreIDRule)(nil)

func (tprsir *TaskPreferenceRequiredStoreIDRule) Check(item *TaskPreference) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{tprsir.Message}
	}
	return []string{}
}

type TaskPreferenceAisleLengthRule struct {
	MaxLength int
}

var _ TaskPreferenceRule = (*TaskPreferenceAisleLengthRule)(nil)

func (tpalr *TaskPreferenceAisleLengthRule) Check(item *TaskPreference) []string {
	size := len(item.Aisle)
	if size > tpalr.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, tpalr.MaxLength)}
	}
	return []string{}
}

type TaskPreferenceActiveGuardRule struct {
	Limit int
}

var _ TaskPreferenceRule = (*TaskPreferenceActiveGuardRule)(nil)

func (tpagr *TaskPreferenceActiveGuardRule) Check(item *TaskPreference) []string {
	if item.Active && item.BasketSize > tpagr.Limit {
		return []string{fmt.Sprintf("basket size %v exceeds %v while active", item.BasketSize, tpagr.Limit)}
	}
	return []string{}
}

type TaskPreferenceRequiredAisleRule struct {
	Message string
}

var _ TaskPreferenceRule = (*TaskPreferenceRequiredAisleRule)(nil)

func (tprar *TaskPreferenceRequiredAisleRule) Check(item *TaskPreference) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{tprar.Message}
	}
	return []string{}
}

// TaskPreferenceValidator runs every rule of a task preference.
type TaskPreferenceValidator struct {
	Rules []TaskPreferenceRule
}

func (tpv *TaskPreferenceValidator) Validate(item *TaskPreference) []string {
	problems := []string{}
	for _, rule := range tpv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tpv *TaskPreferenceValidator) RequireValid(item *TaskPreference) error {
	problems := tpv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpv *TaskPreferenceValidator) ValidateAll(items []*TaskPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskPreferenceValidator() *TaskPreferenceValidator {
	return &TaskPreferenceValidator{
		Rules: []TaskPreferenceRule{
			&TaskPreferenceRequiredStoreIDRule{Message: "task preference needs a value"},
			&TaskPreferenceAisleLengthRule{MaxLength: 1000},
			&TaskPreferenceActiveGuardRule{Limit: 64},
			&TaskPreferenceRequiredAisleRule{Message: "task preference needs this field"},
		},
	}
}

// TaskPreferenceModifier is one step of the task preference calculation.
type TaskPreferenceModifier interface {
	Describe() string
	Adjust(item *TaskPreference, value float64) float64
}

type CapTaskPreferenceAdjuster struct {
	Cap float64
}

var _ TaskPreferenceModifier = (*CapTaskPreferenceAdjuster)(nil)

func (c *CapTaskPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskPreferenceAdjuster) Adjust(item *TaskPreference, value float64) float64 {
	return min(value, c.Cap)
}

type TaskPreferenceBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ TaskPreferenceModifier = (*TaskPreferenceBasketSizeOffsetAdjuster)(nil)

func (tpbsoa *TaskPreferenceBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", tpbsoa.Weight)
}

func (tpbsoa *TaskPreferenceBasketSizeOffsetAdjuster) Adjust(item *TaskPreference, value float64) float64 {
	return value + float64(item.BasketSize)*tpbsoa.Weight
}

type TieredTaskPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskPreferenceModifier = (*TieredTaskPreferenceAdjuster)(nil)

func (ttpa *TieredTaskPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttpa.Bounds))
}

func (ttpa *TieredTaskPreferenceAdjuster) Adjust(item *TaskPreference, value float64) float64 {
	for index := range len(ttpa.Bounds) {
		if value <= ttpa.Bounds[index] && index < len(ttpa.Rates) {
			return value * ttpa.Rates[index]
		}
	}
	return value
}

// TaskPreferenceEngine runs the task preference steps in order and keeps a trace of each.
type TaskPreferenceEngine struct {
	Steps   []TaskPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpe *TaskPreferenceEngine) Evaluate(item *TaskPreference) float64 {
	current := item.MeasuredValue()
	tpe.Trace = []string{}
	for _, step := range tpe.Steps {
		next := step.Adjust(item, current)
		tpe.Trace = append(tpe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tpe.Floor, tpe.Ceiling)
}

func (tpe *TaskPreferenceEngine) Explain() string {
	return strings.Join(tpe.Trace, "\n")
}

func (tpe *TaskPreferenceEngine) EvaluateAll(items []*TaskPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpe.Evaluate(item)
	}
	return results
}

func DefaultTaskPreferenceEngine() *TaskPreferenceEngine {
	return &TaskPreferenceEngine{
		Steps: []TaskPreferenceModifier{
			&CapTaskPreferenceAdjuster{Cap: 46239.0},
			&TaskPreferenceBasketSizeOffsetAdjuster{Weight: 0.5},
			&TieredTaskPreferenceAdjuster{
				Bounds: []float64{2899.0, 4111.0, 4653.0, 7228.0},
				Rates:  []float64{0.94, 0.83, 0.89, 1.14},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 87355.4,
	}
}

// TaskPreferenceView how screens and exports show a task preference.
type TaskPreferenceView struct {
	CodeText    string
	LabelText   string
	Active      string
	AisleText   string
	StoreIDText string
	SegmentText string
	BasketSize  string
	StatusLabel string
}

func ToTaskPreferenceView(item *TaskPreference) *TaskPreferenceView {
	return &TaskPreferenceView{
		CodeText:    text.Truncate(item.Code, 40),
		LabelText:   item.Label,
		Active:      fmt.Sprintf("%v", item.Active),
		AisleText:   item.Aisle,
		StoreIDText: item.StoreID,
		SegmentText: item.Segment,
		BasketSize:  strconv.Itoa(item.BasketSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTaskPreferenceViews(items []*TaskPreference) []*TaskPreferenceView {
	views := []*TaskPreferenceView{}
	for _, item := range items {
		views = append(views, ToTaskPreferenceView(item))
	}
	return views
}

func SumTaskPreferenceView(view *TaskPreferenceView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// TaskPreferenceReport totals of task preferences by segment.
type TaskPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tpr *TaskPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tpr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tpr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tpr *TaskPreferenceReport) Render() string {
	tableValue := table.NewTable(tpr.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tpr.Totals)) {
		total := tpr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tpr.Totals)) {
		total := tpr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tpr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskPreferenceReport(title string, items []*TaskPreference, clockValue clock.Clock) *TaskPreferenceReport {
	groups := collections.GroupBy(items, func(entry *TaskPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskPreference) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskPreferenceBudgetFit counts how many amounts fit in a budget of 95787.0, in order.
func TaskPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95787.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeTaskPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TaskPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
