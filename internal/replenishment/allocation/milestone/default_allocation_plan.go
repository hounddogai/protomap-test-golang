package milestone

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultAllocationPlanStatus where a default allocation plan is in its life cycle.
type DefaultAllocationPlanStatus string

const (
	DefaultAllocationPlanStatusDraft     DefaultAllocationPlanStatus = "draft"
	DefaultAllocationPlanStatusPending   DefaultAllocationPlanStatus = "pending"
	DefaultAllocationPlanStatusActive    DefaultAllocationPlanStatus = "active"
	DefaultAllocationPlanStatusSuspended DefaultAllocationPlanStatus = "suspended"
	DefaultAllocationPlanStatusClosed    DefaultAllocationPlanStatus = "closed"
)

// DefaultAllocationPlan is a default allocation plan. Its code is unique within a tenant.
type DefaultAllocationPlan struct {
	Code        string
	Title       string
	ExpiresAt   int
	BatchSize   int
	Ceiling     float64
	EndsAt      int
	Label       string
	ExternalRef string
	Minimum     float64
	Score       float64
	Status      DefaultAllocationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAllocationPlan) IsTerminal() bool {
	switch d.Status {
	case DefaultAllocationPlanStatusClosed:
		return true
	}
	return false
}

func (d *DefaultAllocationPlan) CanMoveTo(next DefaultAllocationPlanStatus) bool {
	switch d.Status {
	case DefaultAllocationPlanStatusDraft:
		return next == DefaultAllocationPlanStatusPending || next == DefaultAllocationPlanStatusClosed
	case DefaultAllocationPlanStatusPending:
		switch next {
		case DefaultAllocationPlanStatusActive, DefaultAllocationPlanStatusClosed:
			return true
		}
		return false
	case DefaultAllocationPlanStatusActive:
		switch next {
		case DefaultAllocationPlanStatusSuspended:
			return true
		}
		return false
	case DefaultAllocationPlanStatusSuspended:
		switch next {
		case DefaultAllocationPlanStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultAllocationPlan) MoveTo(next DefaultAllocationPlanStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default allocation plan %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultAllocationPlan) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DefaultAllocationPlan) WeightedValue() float64 {
	return math.Round((float64(d.BatchSize)+d.Score)*100) / 100
}

func (d *DefaultAllocationPlan) Copy() *DefaultAllocationPlan {
	return &DefaultAllocationPlan{
		Code:        d.Code,
		Title:       d.Title,
		ExpiresAt:   d.ExpiresAt,
		BatchSize:   d.BatchSize,
		Ceiling:     d.Ceiling,
		EndsAt:      d.EndsAt,
		Label:       d.Label,
		ExternalRef: d.ExternalRef,
		Minimum:     d.Minimum,
		Score:       d.Score,
		Status:      d.Status,
	}
}

func (d *DefaultAllocationPlan) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultAllocationPlan starts a default allocation plan in status draft.
func NewDefaultAllocationPlan(code string, title string) *DefaultAllocationPlan {
	return &DefaultAllocationPlan{
		Code:        code,
		Title:       title,
		ExpiresAt:   0,
		BatchSize:   0,
		Ceiling:     0.0,
		EndsAt:      0,
		Label:       "",
		ExternalRef: "",
		Minimum:     0.0,
		Score:       0.0,
		Status:      DefaultAllocationPlanStatusDraft,
	}
}

// DefaultAllocationPlanRule is a rule a default allocation plan must pass. Check returns its problems, or
// none.
type DefaultAllocationPlanRule interface {
	Check(item *DefaultAllocationPlan) []string
}

type DefaultAllocationPlanBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultAllocationPlanRule = (*DefaultAllocationPlanBatchSizeRangeRule)(nil)

func (d *DefaultAllocationPlanBatchSizeRangeRule) Check(item *DefaultAllocationPlan) []string {
	value := item.BatchSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultAllocationPlanAllowedExternalRefRule struct {
	Allowed []string
}

var _ DefaultAllocationPlanRule = (*DefaultAllocationPlanAllowedExternalRefRule)(nil)

func (d *DefaultAllocationPlanAllowedExternalRefRule) Check(item *DefaultAllocationPlan) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is not allowed", item.ExternalRef)}
	}
	return []string{}
}

type DefaultAllocationPlanCodeLengthRule struct {
	MaxLength int
}

var _ DefaultAllocationPlanRule = (*DefaultAllocationPlanCodeLengthRule)(nil)

func (d *DefaultAllocationPlanCodeLengthRule) Check(item *DefaultAllocationPlan) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultAllocationPlanExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultAllocationPlanRule = (*DefaultAllocationPlanExpiresAtRangeRule)(nil)

func (d *DefaultAllocationPlanExpiresAtRangeRule) Check(item *DefaultAllocationPlan) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultAllocationPlanValidator runs every rule of a default allocation plan.
type DefaultAllocationPlanValidator struct {
	Rules []DefaultAllocationPlanRule
}

func (d *DefaultAllocationPlanValidator) Validate(item *DefaultAllocationPlan) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultAllocationPlanValidator) RequireValid(item *DefaultAllocationPlan) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultAllocationPlanValidator) ValidateAll(items []*DefaultAllocationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultAllocationPlanValidator() *DefaultAllocationPlanValidator {
	return &DefaultAllocationPlanValidator{
		Rules: []DefaultAllocationPlanRule{
			&DefaultAllocationPlanBatchSizeRangeRule{Min: 64, Max: 80},
			&DefaultAllocationPlanAllowedExternalRefRule{Allowed: []string{"batched"}},
			&DefaultAllocationPlanCodeLengthRule{MaxLength: 16},
			&DefaultAllocationPlanExpiresAtRangeRule{Min: 32, Max: 3600},
		},
	}
}

// DefaultAllocationPlanAdjuster is one step of the default allocation plan calculation.
type DefaultAllocationPlanAdjuster interface {
	Describe() string
	Adjust(item *DefaultAllocationPlan, value float64) float64
}

type DefaultAllocationPlanMinimumOffsetAdjuster struct {
	Weight float64
}

var _ DefaultAllocationPlanAdjuster = (*DefaultAllocationPlanMinimumOffsetAdjuster)(nil)

func (d *DefaultAllocationPlanMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", d.Weight)
}

func (d *DefaultAllocationPlanMinimumOffsetAdjuster) Adjust(item *DefaultAllocationPlan, value float64) float64 {
	return value + item.Minimum*d.Weight
}

type RoundingDefaultAllocationPlanAdjuster struct {
	Step float64
}

var _ DefaultAllocationPlanAdjuster = (*RoundingDefaultAllocationPlanAdjuster)(nil)

func (r *RoundingDefaultAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultAllocationPlanAdjuster) Adjust(item *DefaultAllocationPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleDefaultAllocationPlanAdjuster struct {
	Factors map[string]float64
}

var _ DefaultAllocationPlanAdjuster = (*TitleDefaultAllocationPlanAdjuster)(nil)

func (tdapa *TitleDefaultAllocationPlanAdjuster) Describe() string {
	return "by title"
}

func (tdapa *TitleDefaultAllocationPlanAdjuster) Adjust(item *DefaultAllocationPlan, value float64) float64 {
	factor, ok := tdapa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDefaultAllocationPlanAdjuster struct {
	Percent float64
}

var _ DefaultAllocationPlanAdjuster = (*PercentDefaultAllocationPlanAdjuster)(nil)

func (p *PercentDefaultAllocationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultAllocationPlanAdjuster) Adjust(item *DefaultAllocationPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultAllocationPlanEngine runs the default allocation plan steps in order and keeps a trace of each.
type DefaultAllocationPlanEngine struct {
	Steps   []DefaultAllocationPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultAllocationPlanEngine) Run(item *DefaultAllocationPlan) float64 {
	current := item.WeightedValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultAllocationPlanEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultAllocationPlanEngine) EvaluateAll(items []*DefaultAllocationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultAllocationPlanEngine() *DefaultAllocationPlanEngine {
	return &DefaultAllocationPlanEngine{
		Steps: []DefaultAllocationPlanAdjuster{
			&DefaultAllocationPlanMinimumOffsetAdjuster{Weight: 0.31},
			&RoundingDefaultAllocationPlanAdjuster{Step: 5.0},
			&TitleDefaultAllocationPlanAdjuster{
				Factors: map[string]float64{"west": 0.79, "north": 0.85, "east": 1.1},
			},
			&PercentDefaultAllocationPlanAdjuster{Percent: 15.3},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 3761.4,
	}
}

// DefaultAllocationPlanBudgetFit counts how many amounts fit in a budget of 44884.0, in order.
func DefaultAllocationPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44884.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeDefaultAllocationPlan runs the default retry policy against a probe that succeeds late.
func ProbeDefaultAllocationPlan() int {
	policy := retry.DefaultPolicy("default-allocation-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDefaultAllocationPlanCode puts a default allocation plan code in its canonical DAP- form.
func NormalizeDefaultAllocationPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DAP-") {
		return clean
	}
	return fmt.Sprintf("DAP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultAllocationPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
