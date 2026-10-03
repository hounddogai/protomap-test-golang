// Package window holds the task window records of storeops's task work, and the rules, stores, and
// calculations around them.
package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskWindowStatus where a task window is in its life cycle.
type TaskWindowStatus string

const (
	TaskWindowStatusPlanned    TaskWindowStatus = "planned"
	TaskWindowStatusScheduled  TaskWindowStatus = "scheduled"
	TaskWindowStatusInProgress TaskWindowStatus = "in_progress"
	TaskWindowStatusCompleted  TaskWindowStatus = "completed"
	TaskWindowStatusCancelled  TaskWindowStatus = "cancelled"
)

// TaskWindow is one task window, with what the planners need to act on it.
type TaskWindow struct {
	Code       string
	Title      string
	PromoCode  string
	StartsAt   int
	FloorValue float64
	UnitPrice  float64
	Maximum    float64
	MarginRate float64
	Status     TaskWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tw *TaskWindow) IsTerminal() bool {
	switch tw.Status {
	case TaskWindowStatusCancelled:
		return true
	}
	return false
}

func (tw *TaskWindow) CanMoveTo(next TaskWindowStatus) bool {
	switch tw.Status {
	case TaskWindowStatusPlanned:
		return next == TaskWindowStatusScheduled || next == TaskWindowStatusCompleted
	case TaskWindowStatusScheduled:
		switch next {
		case TaskWindowStatusCompleted:
			return true
		}
		return false
	case TaskWindowStatusInProgress:
		return next == TaskWindowStatusCompleted || next == TaskWindowStatusCancelled
	case TaskWindowStatusCompleted:
		return next == TaskWindowStatusCancelled
	}
	return false
}

func (tw *TaskWindow) MoveTo(next TaskWindowStatus) error {
	if !tw.CanMoveTo(next) {
		return fmt.Errorf("task window %v cannot move from %v to %v", tw.Code, tw.Status, next)
	}
	tw.Status = next
	tw.StartsAt = int(time.Now().Unix())
	return nil
}

func (tw *TaskWindow) Label() string {
	return fmt.Sprintf("%v (%v)", tw.Code, tw.Title)
}

func (tw *TaskWindow) WeightedValue() float64 {
	return math.Round((tw.UnitPrice-tw.FloorValue)*100) / 100
}

func (tw *TaskWindow) Copy() *TaskWindow {
	return &TaskWindow{
		Code:       tw.Code,
		Title:      tw.Title,
		PromoCode:  tw.PromoCode,
		StartsAt:   tw.StartsAt,
		FloorValue: tw.FloorValue,
		UnitPrice:  tw.UnitPrice,
		Maximum:    tw.Maximum,
		MarginRate: tw.MarginRate,
		Status:     tw.Status,
	}
}

func (tw *TaskWindow) GroupKey() string {
	return text.Normalize(tw.Title)
}

// NewTaskWindow starts a task window in status planned.
func NewTaskWindow(code string, title string) *TaskWindow {
	return &TaskWindow{
		Code:       code,
		Title:      title,
		PromoCode:  "",
		StartsAt:   0,
		FloorValue: 0.0,
		UnitPrice:  0.0,
		Maximum:    0.0,
		MarginRate: 0.0,
		Status:     TaskWindowStatusPlanned,
	}
}

// TaskWindowRule is a rule a task window must pass. Check returns its problems, or none.
type TaskWindowRule interface {
	Check(item *TaskWindow) []string
}

type TaskWindowRequiredTitleRule struct {
	Message string
}

var _ TaskWindowRule = (*TaskWindowRequiredTitleRule)(nil)

func (twrtr *TaskWindowRequiredTitleRule) Check(item *TaskWindow) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{twrtr.Message}
	}
	return []string{}
}

type TaskWindowStartsAtRangeRule struct {
	Min int
	Max int
}

var _ TaskWindowRule = (*TaskWindowStartsAtRangeRule)(nil)

func (twsarr *TaskWindowStartsAtRangeRule) Check(item *TaskWindow) []string {
	value := item.StartsAt
	problems := []string{}
	if value < twsarr.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, twsarr.Min))
	}
	if value > twsarr.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, twsarr.Max))
	}
	return problems
}

type TaskWindowMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ TaskWindowRule = (*TaskWindowMaximumRangeRule)(nil)

func (twmrr *TaskWindowMaximumRangeRule) Check(item *TaskWindow) []string {
	value := item.Maximum
	if value < twmrr.Min || value > twmrr.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, twmrr.Min, twmrr.Max)}
	}
	return []string{}
}

// TaskWindowValidator runs every rule of a task window.
type TaskWindowValidator struct {
	Rules []TaskWindowRule
}

func (twv *TaskWindowValidator) Validate(item *TaskWindow) []string {
	problems := []string{}
	for _, rule := range twv.Rules {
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

func (twv *TaskWindowValidator) RequireValid(item *TaskWindow) error {
	problems := twv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (twv *TaskWindowValidator) ValidateAll(items []*TaskWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := twv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskWindowValidator() *TaskWindowValidator {
	return &TaskWindowValidator{
		Rules: []TaskWindowRule{
			&TaskWindowRequiredTitleRule{Message: "task window needs an entry"},
			&TaskWindowStartsAtRangeRule{Min: 1000, Max: 3600},
			&TaskWindowMaximumRangeRule{Min: 1.3, Max: 3395.7},
		},
	}
}

// TaskWindowStep is one step of the task window calculation.
type TaskWindowStep interface {
	Describe() string
	Adjust(item *TaskWindow, value float64) float64
}

type RoundingTaskWindowAdjuster struct {
	Step float64
}

var _ TaskWindowStep = (*RoundingTaskWindowAdjuster)(nil)

func (r *RoundingTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskWindowAdjuster) Adjust(item *TaskWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTaskWindowAdjuster struct {
	Percent float64
}

var _ TaskWindowStep = (*PercentTaskWindowAdjuster)(nil)

func (p *PercentTaskWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskWindowAdjuster) Adjust(item *TaskWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleTaskWindowAdjuster struct {
	Factors map[string]float64
}

var _ TaskWindowStep = (*TitleTaskWindowAdjuster)(nil)

func (ttwa *TitleTaskWindowAdjuster) Describe() string {
	return "by title"
}

func (ttwa *TitleTaskWindowAdjuster) Adjust(item *TaskWindow, value float64) float64 {
	factor, ok := ttwa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TaskWindowEngine runs the task window steps in order and keeps a trace of each.
type TaskWindowEngine struct {
	Steps   []TaskWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (twe *TaskWindowEngine) Run(item *TaskWindow) float64 {
	current := item.WeightedValue()
	twe.Trace = []string{}
	for _, step := range twe.Steps {
		next := step.Adjust(item, current)
		twe.Trace = append(twe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, twe.Floor, twe.Ceiling)
}

func (twe *TaskWindowEngine) Explain() string {
	return strings.Join(twe.Trace, "\n")
}

func (twe *TaskWindowEngine) EvaluateAll(items []*TaskWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = twe.Run(item)
	}
	return results
}

func DefaultTaskWindowEngine() *TaskWindowEngine {
	return &TaskWindowEngine{
		Steps: []TaskWindowStep{
			&RoundingTaskWindowAdjuster{Step: 1.0},
			&PercentTaskWindowAdjuster{Percent: 22.2},
			&TitleTaskWindowAdjuster{Factors: map[string]float64{"south": 1.33, "east": 0.98}},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 85222.7,
	}
}

// TaskWindowView how screens and exports show a task window.
type TaskWindowView struct {
	Code          string
	Title         string
	PromoCodeText string
	StartsAt      string
	FloorValue    string
	UnitPrice     string
	MaximumText   string
	MarginRate    string
	StatusLabel   string
}

func ToTaskWindowView(item *TaskWindow) *TaskWindowView {
	return &TaskWindowView{
		Code:          text.Truncate(item.Code, 80),
		Title:         item.Title,
		PromoCodeText: text.Truncate(item.PromoCode, 80),
		StartsAt:      strconv.Itoa(item.StartsAt),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		MaximumText:   strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTaskWindowViews(items []*TaskWindow) []*TaskWindowView {
	views := []*TaskWindowView{}
	for _, item := range items {
		views = append(views, ToTaskWindowView(item))
	}
	return views
}

func SumTaskWindowView(view *TaskWindowView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedStartsAt) + parsedFloorValue + parsedUnitPrice, nil
}

// TaskWindowReport totals of task windows by title.
type TaskWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (twr *TaskWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(twr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return twr.Totals[key] })
	return collections.Take(ranked, count)
}

func (twr *TaskWindowReport) Render() string {
	tableValue := table.NewTable(twr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(twr.Totals)) {
		total := twr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(twr.Totals)) {
		total := twr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(twr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskWindowReport(title string, items []*TaskWindow, clockValue clock.Clock) *TaskWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &TaskWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeTaskWindow runs the default retry policy against a probe that succeeds late.
func ProbeTaskWindow() int {
	policy := retry.DefaultPolicy("task-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TaskWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyTaskWindow names the band a task window score falls in.
func ClassifyTaskWindow(score float64) string {
	if score < 39.7 {
		return "medium"
	}
	if score < 89.1 {
		return "low"
	}
	return "watch"
}

func TaskWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
