package target

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryShrinkPlanStatus where a primary shrink plan is in its life cycle.
type PrimaryShrinkPlanStatus string

const (
	PrimaryShrinkPlanStatusIdle     PrimaryShrinkPlanStatus = "idle"
	PrimaryShrinkPlanStatusWarming  PrimaryShrinkPlanStatus = "warming"
	PrimaryShrinkPlanStatusReady    PrimaryShrinkPlanStatus = "ready"
	PrimaryShrinkPlanStatusDraining PrimaryShrinkPlanStatus = "draining"
	PrimaryShrinkPlanStatusStopped  PrimaryShrinkPlanStatus = "stopped"
)

// PrimaryShrinkPlan is the record of a primary shrink plan and its current status.
type PrimaryShrinkPlan struct {
	Code         string
	Label        string
	Cost         float64
	ExternalRef  string
	LeadTimeDays int
	Status       PrimaryShrinkPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryShrinkPlan) IsTerminal() bool {
	switch p.Status {
	case PrimaryShrinkPlanStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryShrinkPlan) CanMoveTo(next PrimaryShrinkPlanStatus) bool {
	switch p.Status {
	case PrimaryShrinkPlanStatusIdle:
		return next == PrimaryShrinkPlanStatusDraining
	case PrimaryShrinkPlanStatusWarming:
		switch next {
		case PrimaryShrinkPlanStatusDraining:
			return true
		}
		return false
	case PrimaryShrinkPlanStatusReady:
		return next == PrimaryShrinkPlanStatusDraining
	case PrimaryShrinkPlanStatusDraining:
		switch next {
		case PrimaryShrinkPlanStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryShrinkPlan) MoveTo(next PrimaryShrinkPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary shrink plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryShrinkPlan) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PrimaryShrinkPlan) AdjustedExposure() float64 {
	return math.Round(p.Cost*float64(p.LeadTimeDays)*100) / 100
}

func (p *PrimaryShrinkPlan) Copy() *PrimaryShrinkPlan {
	return &PrimaryShrinkPlan{
		Code:         p.Code,
		Label:        p.Label,
		Cost:         p.Cost,
		ExternalRef:  p.ExternalRef,
		LeadTimeDays: p.LeadTimeDays,
		Status:       p.Status,
	}
}

func (p *PrimaryShrinkPlan) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryShrinkPlan starts a primary shrink plan in status idle.
func NewPrimaryShrinkPlan(code string, label string) *PrimaryShrinkPlan {
	return &PrimaryShrinkPlan{
		Code:         code,
		Label:        label,
		Cost:         0.0,
		ExternalRef:  "",
		LeadTimeDays: 0,
		Status:       PrimaryShrinkPlanStatusIdle,
	}
}

// PrimaryShrinkPlanRule is a rule a primary shrink plan must pass. Check returns its problems, or none.
type PrimaryShrinkPlanRule interface {
	Check(item *PrimaryShrinkPlan) []string
}

type PrimaryShrinkPlanRequiredCodeRule struct {
	Message string
}

var _ PrimaryShrinkPlanRule = (*PrimaryShrinkPlanRequiredCodeRule)(nil)

func (p *PrimaryShrinkPlanRequiredCodeRule) Check(item *PrimaryShrinkPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryShrinkPlanLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ PrimaryShrinkPlanRule = (*PrimaryShrinkPlanLeadTimeDaysRangeRule)(nil)

func (p *PrimaryShrinkPlanLeadTimeDaysRangeRule) Check(item *PrimaryShrinkPlan) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryShrinkPlanRequiredExternalRefRule struct {
	Message string
}

var _ PrimaryShrinkPlanRule = (*PrimaryShrinkPlanRequiredExternalRefRule)(nil)

func (p *PrimaryShrinkPlanRequiredExternalRefRule) Check(item *PrimaryShrinkPlan) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryShrinkPlanExternalRefLengthRule struct {
	MaxLength int
}

var _ PrimaryShrinkPlanRule = (*PrimaryShrinkPlanExternalRefLengthRule)(nil)

func (p *PrimaryShrinkPlanExternalRefLengthRule) Check(item *PrimaryShrinkPlan) []string {
	size := len(item.ExternalRef)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryShrinkPlanLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryShrinkPlanRule = (*PrimaryShrinkPlanLabelLengthRule)(nil)

func (p *PrimaryShrinkPlanLabelLengthRule) Check(item *PrimaryShrinkPlan) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryShrinkPlanCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryShrinkPlanRule = (*PrimaryShrinkPlanCodeLengthRule)(nil)

func (p *PrimaryShrinkPlanCodeLengthRule) Check(item *PrimaryShrinkPlan) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryShrinkPlanValidator runs every rule of a primary shrink plan.
type PrimaryShrinkPlanValidator struct {
	Rules []PrimaryShrinkPlanRule
}

func (p *PrimaryShrinkPlanValidator) Validate(item *PrimaryShrinkPlan) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryShrinkPlanValidator) RequireValid(item *PrimaryShrinkPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryShrinkPlanValidator) ValidateAll(items []*PrimaryShrinkPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryShrinkPlanValidator() *PrimaryShrinkPlanValidator {
	return &PrimaryShrinkPlanValidator{
		Rules: []PrimaryShrinkPlanRule{
			&PrimaryShrinkPlanRequiredCodeRule{Message: "primary shrink plan needs this field"},
			&PrimaryShrinkPlanLeadTimeDaysRangeRule{Min: 120, Max: 255},
			&PrimaryShrinkPlanRequiredExternalRefRule{Message: "primary shrink plan needs this field"},
			&PrimaryShrinkPlanExternalRefLengthRule{MaxLength: 86400},
			&PrimaryShrinkPlanLabelLengthRule{MaxLength: 120},
			&PrimaryShrinkPlanCodeLengthRule{MaxLength: 80},
		},
	}
}

// PrimaryShrinkPlanModifier is one step of the primary shrink plan calculation.
type PrimaryShrinkPlanModifier interface {
	Describe() string
	Adjust(item *PrimaryShrinkPlan, value float64) float64
}

type LabelPrimaryShrinkPlanAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryShrinkPlanModifier = (*LabelPrimaryShrinkPlanAdjuster)(nil)

func (l *LabelPrimaryShrinkPlanAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPrimaryShrinkPlanAdjuster) Adjust(item *PrimaryShrinkPlan, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPrimaryShrinkPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryShrinkPlanModifier = (*TieredPrimaryShrinkPlanAdjuster)(nil)

func (tpspa *TieredPrimaryShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpspa.Bounds))
}

func (tpspa *TieredPrimaryShrinkPlanAdjuster) Adjust(item *PrimaryShrinkPlan, value float64) float64 {
	for index := range len(tpspa.Bounds) {
		if value <= tpspa.Bounds[index] && index < len(tpspa.Rates) {
			return value * tpspa.Rates[index]
		}
	}
	return value
}

type RoundingPrimaryShrinkPlanAdjuster struct {
	Step float64
}

var _ PrimaryShrinkPlanModifier = (*RoundingPrimaryShrinkPlanAdjuster)(nil)

func (r *RoundingPrimaryShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryShrinkPlanAdjuster) Adjust(item *PrimaryShrinkPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPrimaryShrinkPlanAdjuster struct {
	Minimum float64
}

var _ PrimaryShrinkPlanModifier = (*MinimumPrimaryShrinkPlanAdjuster)(nil)

func (m *MinimumPrimaryShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryShrinkPlanAdjuster) Adjust(item *PrimaryShrinkPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPrimaryShrinkPlanAdjuster struct {
	Cap float64
}

var _ PrimaryShrinkPlanModifier = (*CapPrimaryShrinkPlanAdjuster)(nil)

func (c *CapPrimaryShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryShrinkPlanAdjuster) Adjust(item *PrimaryShrinkPlan, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPrimaryShrinkPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryShrinkPlanModifier = (*FlaggedPrimaryShrinkPlanAdjuster)(nil)

func (f *FlaggedPrimaryShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryShrinkPlanAdjuster) Adjust(item *PrimaryShrinkPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PrimaryShrinkPlanEngine runs the primary shrink plan steps in order and keeps a trace of each.
type PrimaryShrinkPlanEngine struct {
	Steps   []PrimaryShrinkPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryShrinkPlanEngine) Price(item *PrimaryShrinkPlan) float64 {
	current := item.AdjustedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryShrinkPlanEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryShrinkPlanEngine) EvaluateAll(items []*PrimaryShrinkPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryShrinkPlanEngine(flagsValue *flags.Registry) *PrimaryShrinkPlanEngine {
	return &PrimaryShrinkPlanEngine{
		Steps: []PrimaryShrinkPlanModifier{
			&LabelPrimaryShrinkPlanAdjuster{
				Factors: map[string]float64{"south": 0.72, "retail": 1.05, "north": 0.8},
			},
			&TieredPrimaryShrinkPlanAdjuster{
				Bounds: []float64{1838.0, 3514.0, 3957.0},
				Rates:  []float64{1.05, 0.85, 1.12},
			},
			&RoundingPrimaryShrinkPlanAdjuster{Step: 1.0},
			&MinimumPrimaryShrinkPlanAdjuster{Minimum: 47.8},
			&CapPrimaryShrinkPlanAdjuster{Cap: 25784.0},
			&FlaggedPrimaryShrinkPlanAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-shrink-plan-manual",
				Percent: -3.5,
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 2506.9,
	}
}

// PrimaryShrinkPlanView how screens and exports show a primary shrink plan.
type PrimaryShrinkPlanView struct {
	Code         string
	LabelText    string
	CostText     string
	ExternalRef  string
	LeadTimeDays string
	StatusLabel  string
}

func ToPrimaryShrinkPlanView(item *PrimaryShrinkPlan) *PrimaryShrinkPlanView {
	return &PrimaryShrinkPlanView{
		Code:         item.Code,
		LabelText:    item.Label,
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ExternalRef:  text.Truncate(item.ExternalRef, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryShrinkPlanViews(items []*PrimaryShrinkPlan) []*PrimaryShrinkPlanView {
	views := []*PrimaryShrinkPlanView{}
	for _, item := range items {
		views = append(views, ToPrimaryShrinkPlanView(item))
	}
	return views
}

func SumPrimaryShrinkPlanView(view *PrimaryShrinkPlanView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedCost + float64(parsedLeadTimeDays), nil
}

// PrimaryShrinkPlanBudgetFit counts how many amounts fit in a budget of 25850.0, in order.
func PrimaryShrinkPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25850.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryShrinkPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
