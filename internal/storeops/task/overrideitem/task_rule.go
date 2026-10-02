package overrideitem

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

// TaskRuleStatus where a task rule is in its life cycle.
type TaskRuleStatus string

const (
	TaskRuleStatusOpen     TaskRuleStatus = "open"
	TaskRuleStatusInReview TaskRuleStatus = "in_review"
	TaskRuleStatusResolved TaskRuleStatus = "resolved"
	TaskRuleStatusReopened TaskRuleStatus = "reopened"
	TaskRuleStatusArchived TaskRuleStatus = "archived"
)

// TaskRule is the record of a task rule and its current status.
type TaskRule struct {
	Code       string
	Name       string
	Rate       float64
	FloorValue float64
	Region     string
	Segment    string
	MarginRate float64
	Active     bool
	UnitPrice  float64
	Status     TaskRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TaskRule) IsTerminal() bool {
	switch tr.Status {
	case TaskRuleStatusArchived:
		return true
	}
	return false
}

func (tr *TaskRule) CanMoveTo(next TaskRuleStatus) bool {
	switch tr.Status {
	case TaskRuleStatusOpen:
		return next == TaskRuleStatusInReview || next == TaskRuleStatusArchived
	case TaskRuleStatusInReview:
		return next == TaskRuleStatusReopened || next == TaskRuleStatusArchived
	case TaskRuleStatusResolved:
		return next == TaskRuleStatusReopened || next == TaskRuleStatusArchived
	case TaskRuleStatusReopened:
		return next == TaskRuleStatusArchived
	}
	return false
}

func (tr *TaskRule) MoveTo(next TaskRuleStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("task rule %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	return nil
}

func (tr *TaskRule) Label() string {
	return fmt.Sprintf("%v [%v]", tr.Code, tr.Name)
}

func (tr *TaskRule) EffectiveTotal() float64 {
	return math.Round((tr.UnitPrice-tr.Rate)*100) / 100
}

func (tr *TaskRule) Copy() *TaskRule {
	return &TaskRule{
		Code:       tr.Code,
		Name:       tr.Name,
		Rate:       tr.Rate,
		FloorValue: tr.FloorValue,
		Region:     tr.Region,
		Segment:    tr.Segment,
		MarginRate: tr.MarginRate,
		Active:     tr.Active,
		UnitPrice:  tr.UnitPrice,
		Status:     tr.Status,
	}
}

func (tr *TaskRule) GroupKey() string {
	return text.Normalize(tr.Region)
}

// NewTaskRule starts a task rule in status open.
func NewTaskRule(code string, name string) *TaskRule {
	return &TaskRule{
		Code:       code,
		Name:       name,
		Rate:       0.0,
		FloorValue: 0.0,
		Region:     "",
		Segment:    "",
		MarginRate: 0.0,
		Active:     false,
		UnitPrice:  0.0,
		Status:     TaskRuleStatusOpen,
	}
}

// TaskRuleRule is a rule a task rule must pass. Check returns its problems, or none.
type TaskRuleRule interface {
	Check(item *TaskRule) []string
}

type TaskRuleFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ TaskRuleRule = (*TaskRuleFloorValueRangeRule)(nil)

func (trfvrr *TaskRuleFloorValueRangeRule) Check(item *TaskRule) []string {
	value := item.FloorValue
	if value < trfvrr.Min || value > trfvrr.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, trfvrr.Min, trfvrr.Max)}
	}
	return []string{}
}

type TaskRuleMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ TaskRuleRule = (*TaskRuleMarginRateRangeRule)(nil)

func (trmrrr *TaskRuleMarginRateRangeRule) Check(item *TaskRule) []string {
	value := item.MarginRate
	if value < trmrrr.Min || value > trmrrr.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, trmrrr.Min, trmrrr.Max)}
	}
	return []string{}
}

type TaskRuleRegionLengthRule struct {
	MaxLength int
}

var _ TaskRuleRule = (*TaskRuleRegionLengthRule)(nil)

func (trrlr *TaskRuleRegionLengthRule) Check(item *TaskRule) []string {
	size := len(item.Region)
	if size > trrlr.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, trrlr.MaxLength)}
	}
	return []string{}
}

type TaskRuleRequiredSegmentRule struct {
	Message string
}

var _ TaskRuleRule = (*TaskRuleRequiredSegmentRule)(nil)

func (trrsr *TaskRuleRequiredSegmentRule) Check(item *TaskRule) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{trrsr.Message}
	}
	return []string{}
}

// TaskRuleValidator runs every rule of a task rule.
type TaskRuleValidator struct {
	Rules []TaskRuleRule
}

func (trv *TaskRuleValidator) Validate(item *TaskRule) []string {
	problems := []string{}
	for _, rule := range trv.Rules {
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

func (trv *TaskRuleValidator) RequireValid(item *TaskRule) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TaskRuleValidator) ValidateAll(items []*TaskRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskRuleValidator() *TaskRuleValidator {
	return &TaskRuleValidator{
		Rules: []TaskRuleRule{
			&TaskRuleFloorValueRangeRule{Min: 3.0, Max: 2744.2},
			&TaskRuleMarginRateRangeRule{Min: 2.2, Max: 4681.4},
			&TaskRuleRegionLengthRule{MaxLength: 255},
			&TaskRuleRequiredSegmentRule{Message: "task rule needs a value"},
		},
	}
}

// TaskRuleModifier is one step of the task rule calculation.
type TaskRuleModifier interface {
	Describe() string
	Adjust(item *TaskRule, value float64) float64
}

type TaskRuleFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ TaskRuleModifier = (*TaskRuleFloorValueOffsetAdjuster)(nil)

func (trfvoa *TaskRuleFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", trfvoa.Weight)
}

func (trfvoa *TaskRuleFloorValueOffsetAdjuster) Adjust(item *TaskRule, value float64) float64 {
	return value + item.FloorValue*trfvoa.Weight
}

type FlaggedTaskRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TaskRuleModifier = (*FlaggedTaskRuleAdjuster)(nil)

func (f *FlaggedTaskRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTaskRuleAdjuster) Adjust(item *TaskRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumTaskRuleAdjuster struct {
	Minimum float64
}

var _ TaskRuleModifier = (*MinimumTaskRuleAdjuster)(nil)

func (m *MinimumTaskRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskRuleAdjuster) Adjust(item *TaskRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionTaskRuleAdjuster struct {
	Factors map[string]float64
}

var _ TaskRuleModifier = (*RegionTaskRuleAdjuster)(nil)

func (r *RegionTaskRuleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionTaskRuleAdjuster) Adjust(item *TaskRule, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTaskRuleAdjuster struct {
	Percent float64
}

var _ TaskRuleModifier = (*PercentTaskRuleAdjuster)(nil)

func (p *PercentTaskRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskRuleAdjuster) Adjust(item *TaskRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TaskRuleEngine runs the task rule steps in order and keeps a trace of each.
type TaskRuleEngine struct {
	Steps   []TaskRuleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tre *TaskRuleEngine) Compute(item *TaskRule) float64 {
	current := item.EffectiveTotal()
	tre.Trace = []string{}
	for index := range len(tre.Steps) {
		step := tre.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tre.Trace = append(tre.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tre.Floor {
		return tre.Floor
	}
	if current > tre.Ceiling {
		return tre.Ceiling
	}
	return current
}

func (tre *TaskRuleEngine) Explain() string {
	return strings.Join(tre.Trace, "\n")
}

func (tre *TaskRuleEngine) EvaluateAll(items []*TaskRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tre.Compute(item)
	}
	return results
}

func DefaultTaskRuleEngine(flagsValue *flags.Registry) *TaskRuleEngine {
	return &TaskRuleEngine{
		Steps: []TaskRuleModifier{
			&TaskRuleFloorValueOffsetAdjuster{Weight: 0.41},
			&FlaggedTaskRuleAdjuster{Flags: flagsValue, Flag: "task-rule-manual", Percent: -4.1},
			&MinimumTaskRuleAdjuster{Minimum: 32.6},
			&RegionTaskRuleAdjuster{Factors: map[string]float64{"online": 1.29, "east": 0.83}},
			&PercentTaskRuleAdjuster{Percent: 24.7},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 17711.0,
	}
}

// TaskRuleView how screens and exports show a task rule.
type TaskRuleView struct {
	Code           string
	Name           string
	RateText       string
	FloorValue     string
	RegionText     string
	Segment        string
	MarginRateText string
	Active         string
	UnitPriceText  string
	StatusLabel    string
}

func ToTaskRuleView(item *TaskRule) *TaskRuleView {
	return &TaskRuleView{
		Code:           text.Truncate(item.Code, 64),
		Name:           item.Name,
		RateText:       strconv.FormatFloat(item.Rate, 'f', 2, 64),
		FloorValue:     strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		RegionText:     item.Region,
		Segment:        text.Truncate(item.Segment, 64),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Active:         fmt.Sprintf("%v", item.Active),
		UnitPriceText:  strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToTaskRuleViews(items []*TaskRule) []*TaskRuleView {
	views := []*TaskRuleView{}
	for _, item := range items {
		views = append(views, ToTaskRuleView(item))
	}
	return views
}

func SumTaskRuleView(view *TaskRuleView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedRate + parsedFloorValue + parsedMarginRate, nil
}

// TaskRuleReport totals of task rules by region.
type TaskRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (trr *TaskRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(trr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return trr.Totals[key] })
	return collections.Take(ranked, count)
}

func (trr *TaskRuleReport) Render() string {
	tableValue := table.NewTable(trr.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(trr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskRuleReport(title string, items []*TaskRule, clockValue clock.Clock) *TaskRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &TaskRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TaskRuleBudgetFit counts how many amounts fit in a budget of 70148.0, in order.
func TaskRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70148.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeTaskRule runs the default retry policy against a probe that succeeds late.
func ProbeTaskRule() int {
	policy := retry.DefaultPolicy("task-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyTaskRule names the band a task rule score falls in.
func ClassifyTaskRule(score float64) string {
	if score < 6.4 {
		return "high"
	}
	if score < 77.1 {
		return "medium"
	}
	if score < 82.4 {
		return "ok"
	}
	if score < 90.2 {
		return "critical"
	}
	return "low"
}

func TaskRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
