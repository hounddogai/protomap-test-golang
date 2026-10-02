// Package quota holds the task quota records of storeops's task work, and the rules, stores, and calculations
// around them.
package quota

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskQuotaStatus where a task quota is in its life cycle.
type TaskQuotaStatus string

const (
	TaskQuotaStatusProposed  TaskQuotaStatus = "proposed"
	TaskQuotaStatusApproved  TaskQuotaStatus = "approved"
	TaskQuotaStatusRejected  TaskQuotaStatus = "rejected"
	TaskQuotaStatusWithdrawn TaskQuotaStatus = "withdrawn"
)

// TaskQuota is a task quota as the task team keeps it.
type TaskQuota struct {
	Code       string
	Title      string
	MarginRate float64
	UnitPrice  float64
	Notes      string
	Status     TaskQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tq *TaskQuota) IsTerminal() bool {
	switch tq.Status {
	case TaskQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (tq *TaskQuota) CanMoveTo(next TaskQuotaStatus) bool {
	switch tq.Status {
	case TaskQuotaStatusProposed:
		switch next {
		case TaskQuotaStatusApproved, TaskQuotaStatusRejected:
			return true
		}
		return false
	case TaskQuotaStatusApproved:
		switch next {
		case TaskQuotaStatusRejected, TaskQuotaStatusWithdrawn:
			return true
		}
		return false
	case TaskQuotaStatusRejected:
		return next == TaskQuotaStatusWithdrawn
	}
	return false
}

func (tq *TaskQuota) MoveTo(next TaskQuotaStatus) error {
	if !tq.CanMoveTo(next) {
		return fmt.Errorf("task quota %v cannot move from %v to %v", tq.Code, tq.Status, next)
	}
	tq.Status = next
	return nil
}

func (tq *TaskQuota) Label() string {
	return fmt.Sprintf("%v (%v)", tq.Code, tq.Title)
}

func (tq *TaskQuota) WeightedLoad() float64 {
	return math.Round((tq.MarginRate-tq.UnitPrice)*100) / 100
}

func (tq *TaskQuota) Copy() *TaskQuota {
	return &TaskQuota{
		Code:       tq.Code,
		Title:      tq.Title,
		MarginRate: tq.MarginRate,
		UnitPrice:  tq.UnitPrice,
		Notes:      tq.Notes,
		Status:     tq.Status,
	}
}

func (tq *TaskQuota) GroupKey() string {
	return text.Normalize(tq.Title)
}

// NewTaskQuota starts a task quota in status proposed.
func NewTaskQuota(code string, title string) *TaskQuota {
	return &TaskQuota{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		UnitPrice:  0.0,
		Notes:      "",
		Status:     TaskQuotaStatusProposed,
	}
}

// TaskQuotaRule is a rule a task quota must pass. Check returns its problems, or none.
type TaskQuotaRule interface {
	Check(item *TaskQuota) []string
}

type TaskQuotaRequiredCodeRule struct {
	Message string
}

var _ TaskQuotaRule = (*TaskQuotaRequiredCodeRule)(nil)

func (tqrcr *TaskQuotaRequiredCodeRule) Check(item *TaskQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tqrcr.Message}
	}
	return []string{}
}

type TaskQuotaRequiredNotesRule struct {
	Message string
}

var _ TaskQuotaRule = (*TaskQuotaRequiredNotesRule)(nil)

func (tqrnr *TaskQuotaRequiredNotesRule) Check(item *TaskQuota) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{tqrnr.Message}
	}
	return []string{}
}

type TaskQuotaUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ TaskQuotaRule = (*TaskQuotaUnitPriceRangeRule)(nil)

func (tquprr *TaskQuotaUnitPriceRangeRule) Check(item *TaskQuota) []string {
	value := item.UnitPrice
	if value < tquprr.Min || value > tquprr.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, tquprr.Min, tquprr.Max)}
	}
	return []string{}
}

// TaskQuotaValidator runs every rule of a task quota.
type TaskQuotaValidator struct {
	Rules []TaskQuotaRule
}

func (tqv *TaskQuotaValidator) Validate(item *TaskQuota) []string {
	problems := []string{}
	for _, rule := range tqv.Rules {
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

func (tqv *TaskQuotaValidator) RequireValid(item *TaskQuota) error {
	problems := tqv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tqv *TaskQuotaValidator) ValidateAll(items []*TaskQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tqv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTaskQuotaValidator() *TaskQuotaValidator {
	return &TaskQuotaValidator{
		Rules: []TaskQuotaRule{
			&TaskQuotaRequiredCodeRule{Message: "task quota needs an entry"},
			&TaskQuotaRequiredNotesRule{Message: "task quota needs a value"},
			&TaskQuotaUnitPriceRangeRule{Min: 4.7, Max: 4002.2},
		},
	}
}

// TaskQuotaModifier is one step of the task quota calculation.
type TaskQuotaModifier interface {
	Describe() string
	Adjust(item *TaskQuota, value float64) float64
}

type TieredTaskQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TaskQuotaModifier = (*TieredTaskQuotaAdjuster)(nil)

func (ttqa *TieredTaskQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttqa.Bounds))
}

func (ttqa *TieredTaskQuotaAdjuster) Adjust(item *TaskQuota, value float64) float64 {
	for index := range len(ttqa.Bounds) {
		if value <= ttqa.Bounds[index] && index < len(ttqa.Rates) {
			return value * ttqa.Rates[index]
		}
	}
	return value
}

type RoundingTaskQuotaAdjuster struct {
	Step float64
}

var _ TaskQuotaModifier = (*RoundingTaskQuotaAdjuster)(nil)

func (r *RoundingTaskQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTaskQuotaAdjuster) Adjust(item *TaskQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TaskQuotaMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ TaskQuotaModifier = (*TaskQuotaMarginRateOffsetAdjuster)(nil)

func (tqmroa *TaskQuotaMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", tqmroa.Weight)
}

func (tqmroa *TaskQuotaMarginRateOffsetAdjuster) Adjust(item *TaskQuota, value float64) float64 {
	return value + item.MarginRate*tqmroa.Weight
}

type CapTaskQuotaAdjuster struct {
	Cap float64
}

var _ TaskQuotaModifier = (*CapTaskQuotaAdjuster)(nil)

func (c *CapTaskQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTaskQuotaAdjuster) Adjust(item *TaskQuota, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumTaskQuotaAdjuster struct {
	Minimum float64
}

var _ TaskQuotaModifier = (*MinimumTaskQuotaAdjuster)(nil)

func (m *MinimumTaskQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTaskQuotaAdjuster) Adjust(item *TaskQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TaskQuotaEngine runs the task quota steps in order and keeps a trace of each.
type TaskQuotaEngine struct {
	Steps   []TaskQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tqe *TaskQuotaEngine) Run(item *TaskQuota) float64 {
	current := item.WeightedLoad()
	tqe.Trace = []string{}
	for index := range len(tqe.Steps) {
		step := tqe.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tqe.Trace = append(tqe.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tqe.Floor {
		return tqe.Floor
	}
	if current > tqe.Ceiling {
		return tqe.Ceiling
	}
	return current
}

func (tqe *TaskQuotaEngine) Explain() string {
	return strings.Join(tqe.Trace, "\n")
}

func (tqe *TaskQuotaEngine) EvaluateAll(items []*TaskQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tqe.Run(item)
	}
	return results
}

func DefaultTaskQuotaEngine() *TaskQuotaEngine {
	return &TaskQuotaEngine{
		Steps: []TaskQuotaModifier{
			&TieredTaskQuotaAdjuster{Bounds: []float64{2618.0, 7510.0}, Rates: []float64{1.19, 1.17}},
			&RoundingTaskQuotaAdjuster{Step: 1.0},
			&TaskQuotaMarginRateOffsetAdjuster{Weight: 0.06},
			&CapTaskQuotaAdjuster{Cap: 26817.0},
			&MinimumTaskQuotaAdjuster{Minimum: 37.0},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 73657.4,
	}
}

// TaskQuotaView how screens and exports show a task quota.
type TaskQuotaView struct {
	CodeText    string
	Title       string
	MarginRate  string
	UnitPrice   string
	Notes       string
	StatusLabel string
}

func ToTaskQuotaView(item *TaskQuota) *TaskQuotaView {
	return &TaskQuotaView{
		CodeText:    item.Code,
		Title:       item.Title,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Notes:       text.Truncate(item.Notes, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTaskQuotaViews(items []*TaskQuota) []*TaskQuotaView {
	views := []*TaskQuotaView{}
	for _, item := range items {
		views = append(views, ToTaskQuotaView(item))
	}
	return views
}

func SumTaskQuotaView(view *TaskQuotaView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMarginRate + parsedUnitPrice, nil
}

// NormalizeTaskQuotaCode puts a task quota code in its canonical TQ- form.
func NormalizeTaskQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TQ-") {
		return clean
	}
	return fmt.Sprintf("TQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TaskQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
