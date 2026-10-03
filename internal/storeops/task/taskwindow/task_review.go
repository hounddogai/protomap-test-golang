package taskwindow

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

// TaskReviewStatus where a task review is in its life cycle.
type TaskReviewStatus string

const (
	TaskReviewStatusRequested TaskReviewStatus = "requested"
	TaskReviewStatusGranted   TaskReviewStatus = "granted"
	TaskReviewStatusRevoked   TaskReviewStatus = "revoked"
	TaskReviewStatusExpired   TaskReviewStatus = "expired"
)

// TaskReview is one task review, with what the planners need to act on it.
type TaskReview struct {
	Code         string
	Label        string
	EndsAt       int
	UpdatedAt    int
	Margin       float64
	Tags         []string
	SKU          string
	Attempts     int
	BatchSize    int
	ContactEmail string
	Status       TaskReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TaskReview) IsTerminal() bool {
	switch tr.Status {
	case TaskReviewStatusExpired:
		return true
	}
	return false
}

func (tr *TaskReview) CanMoveTo(next TaskReviewStatus) bool {
	switch tr.Status {
	case TaskReviewStatusRequested:
		return next == TaskReviewStatusGranted || next == TaskReviewStatusExpired
	case TaskReviewStatusGranted:
		return next == TaskReviewStatusRevoked || next == TaskReviewStatusExpired
	case TaskReviewStatusRevoked:
		switch next {
		case TaskReviewStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tr *TaskReview) MoveTo(next TaskReviewStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("task review %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	tr.EndsAt = int(time.Now().Unix())
	return nil
}

func (tr *TaskReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "task review", tr.Code)
}

func (tr *TaskReview) HasTag(tag string) bool {
	for _, candidate := range tr.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (tr *TaskReview) NetTotal() float64 {
	return math.Round(tr.Margin*float64(tr.Attempts)*100) / 100
}

func (tr *TaskReview) Copy() *TaskReview {
	return &TaskReview{
		Code:         tr.Code,
		Label:        tr.Label,
		EndsAt:       tr.EndsAt,
		UpdatedAt:    tr.UpdatedAt,
		Margin:       tr.Margin,
		Tags:         tr.Tags,
		SKU:          tr.SKU,
		Attempts:     tr.Attempts,
		BatchSize:    tr.BatchSize,
		ContactEmail: tr.ContactEmail,
		Status:       tr.Status,
	}
}

func (tr *TaskReview) GroupKey() string {
	return text.Normalize(tr.Label)
}

// NewTaskReview starts a task review in status requested.
func NewTaskReview(code string, label string) *TaskReview {
	return &TaskReview{
		Code:         code,
		Label:        label,
		EndsAt:       0,
		UpdatedAt:    0,
		Margin:       0.0,
		Tags:         []string{},
		SKU:          "",
		Attempts:     0,
		BatchSize:    0,
		ContactEmail: "",
		Status:       TaskReviewStatusRequested,
	}
}

// TaskReviewRule is a rule a task review must pass. Check returns its problems, or none.
type TaskReviewRule interface {
	Check(item *TaskReview) []string
}

type TaskReviewRequiredContactEmailRule struct {
	Message string
}

var _ TaskReviewRule = (*TaskReviewRequiredContactEmailRule)(nil)

func (trrcer *TaskReviewRequiredContactEmailRule) Check(item *TaskReview) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{trrcer.Message}
	}
	return []string{}
}

type TaskReviewCodeLengthRule struct {
	MaxLength int
}

var _ TaskReviewRule = (*TaskReviewCodeLengthRule)(nil)

func (trclr *TaskReviewCodeLengthRule) Check(item *TaskReview) []string {
	size := len(item.Code)
	if size > trclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, trclr.MaxLength)}
	}
	return []string{}
}

type TaskReviewLabelLengthRule struct {
	MaxLength int
}

var _ TaskReviewRule = (*TaskReviewLabelLengthRule)(nil)

func (trllr *TaskReviewLabelLengthRule) Check(item *TaskReview) []string {
	size := len(item.Label)
	if size > trllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, trllr.MaxLength)}
	}
	return []string{}
}

type TaskReviewAttemptsRangeRule struct {
	Min int
	Max int
}

var _ TaskReviewRule = (*TaskReviewAttemptsRangeRule)(nil)

func (trarr *TaskReviewAttemptsRangeRule) Check(item *TaskReview) []string {
	value := item.Attempts
	problems := []string{}
	if value < trarr.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, trarr.Min))
	}
	if value > trarr.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, trarr.Max))
	}
	return problems
}

type TaskReviewCodePrefixRule struct {
	Prefix string
}

var _ TaskReviewRule = (*TaskReviewCodePrefixRule)(nil)

func (trcpr *TaskReviewCodePrefixRule) Check(item *TaskReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(trcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", trcpr.Prefix)}
	}
	return []string{}
}

// TaskReviewValidator runs every rule of a task review.
type TaskReviewValidator struct {
	Rules []TaskReviewRule
}

func (trv *TaskReviewValidator) Validate(item *TaskReview) []string {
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

func (trv *TaskReviewValidator) RequireValid(item *TaskReview) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TaskReviewValidator) ValidateAll(items []*TaskReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskReviewValidator() *TaskReviewValidator {
	return &TaskReviewValidator{
		Rules: []TaskReviewRule{
			&TaskReviewRequiredContactEmailRule{Message: "task review needs this field"},
			&TaskReviewCodeLengthRule{MaxLength: 3600},
			&TaskReviewLabelLengthRule{MaxLength: 86400},
			&TaskReviewAttemptsRangeRule{Min: 120, Max: 3600},
			&TaskReviewCodePrefixRule{Prefix: "X"},
		},
	}
}

// TaskReviewAdjuster is one step of the task review calculation.
type TaskReviewAdjuster interface {
	Describe() string
	Adjust(item *TaskReview, value float64) float64
}

type TaskReviewEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ TaskReviewAdjuster = (*TaskReviewEndsAtOffsetAdjuster)(nil)

func (treaoa *TaskReviewEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", treaoa.Weight)
}

func (treaoa *TaskReviewEndsAtOffsetAdjuster) Adjust(item *TaskReview, value float64) float64 {
	return value + float64(item.EndsAt)*treaoa.Weight
}

type CapTaskReviewAdjuster struct {
	Cap float64
}

var _ TaskReviewAdjuster = (*CapTaskReviewAdjuster)(nil)

func (c *CapTaskReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskReviewAdjuster) Adjust(item *TaskReview, value float64) float64 {
	return min(value, c.Cap)
}

type PercentTaskReviewAdjuster struct {
	Percent float64
}

var _ TaskReviewAdjuster = (*PercentTaskReviewAdjuster)(nil)

func (p *PercentTaskReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTaskReviewAdjuster) Adjust(item *TaskReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TaskReviewEngine runs the task review steps in order and keeps a trace of each.
type TaskReviewEngine struct {
	Steps   []TaskReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tre *TaskReviewEngine) Compute(item *TaskReview) float64 {
	current := item.NetTotal()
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

func (tre *TaskReviewEngine) Explain() string {
	return strings.Join(tre.Trace, "\n")
}

func (tre *TaskReviewEngine) EvaluateAll(items []*TaskReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tre.Compute(item)
	}
	return results
}

func DefaultTaskReviewEngine() *TaskReviewEngine {
	return &TaskReviewEngine{
		Steps: []TaskReviewAdjuster{
			&TaskReviewEndsAtOffsetAdjuster{Weight: 0.05},
			&CapTaskReviewAdjuster{Cap: 23962.0},
			&PercentTaskReviewAdjuster{Percent: -21.4},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 54723.3,
	}
}

// TaskReviewReport totals of task reviews by label.
type TaskReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (trr *TaskReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(trr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return trr.Totals[key] })
	return collections.Take(ranked, count)
}

func (trr *TaskReviewReport) Render() string {
	tableValue := table.NewTable(trr.Title, []string{"label", "count", "total", "share"})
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

func BuildTaskReviewReport(title string, items []*TaskReview, clockValue clock.Clock) *TaskReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &TaskReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func TaskReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TaskReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeTaskReviewCode puts a task review code in its canonical TR- form.
func NormalizeTaskReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TR-") {
		return clean
	}
	return fmt.Sprintf("TR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyTaskReview names the band a task review score falls in.
func ClassifyTaskReview(score float64) string {
	if score < 3.1 {
		return "ok"
	}
	if score < 18.5 {
		return "elevated"
	}
	if score < 29.5 {
		return "minimal"
	}
	if score < 37.0 {
		return "high"
	}
	return "critical"
}
