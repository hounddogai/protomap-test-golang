// Package adjustment holds the planogram adjustment records of assortment's planogram work, and the rules,
// stores, and calculations around them.
package adjustment

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramAdjustmentStatus where a planogram adjustment is in its life cycle.
type PlanogramAdjustmentStatus string

const (
	PlanogramAdjustmentStatusOpen     PlanogramAdjustmentStatus = "open"
	PlanogramAdjustmentStatusInReview PlanogramAdjustmentStatus = "in_review"
	PlanogramAdjustmentStatusResolved PlanogramAdjustmentStatus = "resolved"
	PlanogramAdjustmentStatusReopened PlanogramAdjustmentStatus = "reopened"
	PlanogramAdjustmentStatusArchived PlanogramAdjustmentStatus = "archived"
)

// PlanogramAdjustment is the record of a planogram adjustment and its current status.
type PlanogramAdjustment struct {
	Code      string
	Title     string
	PromoCode string
	Attempts  int
	CreatedAt int
	Status    PlanogramAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramAdjustment) IsTerminal() bool {
	switch p.Status {
	case PlanogramAdjustmentStatusArchived:
		return true
	}
	return false
}

func (p *PlanogramAdjustment) CanMoveTo(next PlanogramAdjustmentStatus) bool {
	switch p.Status {
	case PlanogramAdjustmentStatusOpen:
		return next == PlanogramAdjustmentStatusReopened
	case PlanogramAdjustmentStatusInReview:
		return next == PlanogramAdjustmentStatusResolved || next == PlanogramAdjustmentStatusReopened
	case PlanogramAdjustmentStatusResolved:
		switch next {
		case PlanogramAdjustmentStatusArchived:
			return true
		}
		return false
	case PlanogramAdjustmentStatusReopened:
		switch next {
		case PlanogramAdjustmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramAdjustment) MoveTo(next PlanogramAdjustmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram adjustment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "planogram adjustment", p.Code)
}

func (p *PlanogramAdjustment) WeightedExposure() float64 {
	return math.Round(float64(p.CreatedAt)*float64(p.Attempts)*100) / 100
}

func (p *PlanogramAdjustment) Copy() *PlanogramAdjustment {
	return &PlanogramAdjustment{
		Code:      p.Code,
		Title:     p.Title,
		PromoCode: p.PromoCode,
		Attempts:  p.Attempts,
		CreatedAt: p.CreatedAt,
		Status:    p.Status,
	}
}

func (p *PlanogramAdjustment) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPlanogramAdjustment starts a planogram adjustment in status open.
func NewPlanogramAdjustment(code string, title string) *PlanogramAdjustment {
	return &PlanogramAdjustment{
		Code:      code,
		Title:     title,
		PromoCode: "",
		Attempts:  0,
		CreatedAt: 0,
		Status:    PlanogramAdjustmentStatusOpen,
	}
}

// PlanogramAdjustmentRule is a rule a planogram adjustment must pass. Check returns its problems, or none.
type PlanogramAdjustmentRule interface {
	Check(item *PlanogramAdjustment) []string
}

type PlanogramAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ PlanogramAdjustmentRule = (*PlanogramAdjustmentCodePrefixRule)(nil)

func (p *PlanogramAdjustmentCodePrefixRule) Check(item *PlanogramAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ PlanogramAdjustmentRule = (*PlanogramAdjustmentTitleLengthRule)(nil)

func (p *PlanogramAdjustmentTitleLengthRule) Check(item *PlanogramAdjustment) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramAdjustmentRequiredTitleRule struct {
	Message string
}

var _ PlanogramAdjustmentRule = (*PlanogramAdjustmentRequiredTitleRule)(nil)

func (p *PlanogramAdjustmentRequiredTitleRule) Check(item *PlanogramAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramAdjustmentRule = (*PlanogramAdjustmentCodeLengthRule)(nil)

func (p *PlanogramAdjustmentCodeLengthRule) Check(item *PlanogramAdjustment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramAdjustmentValidator runs every rule of a planogram adjustment.
type PlanogramAdjustmentValidator struct {
	Rules []PlanogramAdjustmentRule
}

func (p *PlanogramAdjustmentValidator) Validate(item *PlanogramAdjustment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PlanogramAdjustmentValidator) RequireValid(item *PlanogramAdjustment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramAdjustmentValidator) ValidateAll(items []*PlanogramAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramAdjustmentValidator() *PlanogramAdjustmentValidator {
	return &PlanogramAdjustmentValidator{
		Rules: []PlanogramAdjustmentRule{
			&PlanogramAdjustmentCodePrefixRule{Prefix: "REF"},
			&PlanogramAdjustmentTitleLengthRule{MaxLength: 120},
			&PlanogramAdjustmentRequiredTitleRule{Message: "planogram adjustment needs a value"},
			&PlanogramAdjustmentCodeLengthRule{MaxLength: 80},
		},
	}
}

// PlanogramAdjustmentModifier is one step of the planogram adjustment calculation.
type PlanogramAdjustmentModifier interface {
	Describe() string
	Adjust(item *PlanogramAdjustment, value float64) float64
}

type FlaggedPlanogramAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramAdjustmentModifier = (*FlaggedPlanogramAdjustmentAdjuster)(nil)

func (f *FlaggedPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramAdjustmentAdjuster) Adjust(item *PlanogramAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPlanogramAdjustmentAdjuster struct {
	Minimum float64
}

var _ PlanogramAdjustmentModifier = (*MinimumPlanogramAdjustmentAdjuster)(nil)

func (m *MinimumPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramAdjustmentAdjuster) Adjust(item *PlanogramAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPlanogramAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramAdjustmentModifier = (*TieredPlanogramAdjustmentAdjuster)(nil)

func (tpaa *TieredPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpaa.Bounds))
}

func (tpaa *TieredPlanogramAdjustmentAdjuster) Adjust(item *PlanogramAdjustment, value float64) float64 {
	for index := range len(tpaa.Bounds) {
		if value <= tpaa.Bounds[index] && index < len(tpaa.Rates) {
			return value * tpaa.Rates[index]
		}
	}
	return value
}

type RoundingPlanogramAdjustmentAdjuster struct {
	Step float64
}

var _ PlanogramAdjustmentModifier = (*RoundingPlanogramAdjustmentAdjuster)(nil)

func (r *RoundingPlanogramAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramAdjustmentAdjuster) Adjust(item *PlanogramAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PlanogramAdjustmentEngine runs the planogram adjustment steps in order and keeps a trace of each.
type PlanogramAdjustmentEngine struct {
	Steps   []PlanogramAdjustmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramAdjustmentEngine) Run(item *PlanogramAdjustment) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramAdjustmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramAdjustmentEngine) EvaluateAll(items []*PlanogramAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramAdjustmentEngine(flagsValue *flags.Registry) *PlanogramAdjustmentEngine {
	return &PlanogramAdjustmentEngine{
		Steps: []PlanogramAdjustmentModifier{
			&FlaggedPlanogramAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "planogram-adjustment-primary",
				Percent: -4.9,
			},
			&MinimumPlanogramAdjustmentAdjuster{Minimum: 20.4},
			&TieredPlanogramAdjustmentAdjuster{
				Bounds: []float64{1185.0, 1735.0, 4183.0},
				Rates:  []float64{0.91, 1.07, 1.09},
			},
			&RoundingPlanogramAdjustmentAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 79498.5,
	}
}

// PlanogramAdjustmentView how screens and exports show a planogram adjustment.
type PlanogramAdjustmentView struct {
	Code          string
	TitleText     string
	PromoCodeText string
	Attempts      string
	CreatedAtText string
	StatusLabel   string
}

func ToPlanogramAdjustmentView(item *PlanogramAdjustment) *PlanogramAdjustmentView {
	return &PlanogramAdjustmentView{
		Code:          item.Code,
		TitleText:     item.Title,
		PromoCodeText: item.PromoCode,
		Attempts:      strconv.Itoa(item.Attempts),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramAdjustmentViews(items []*PlanogramAdjustment) []*PlanogramAdjustmentView {
	views := []*PlanogramAdjustmentView{}
	for _, item := range items {
		views = append(views, ToPlanogramAdjustmentView(item))
	}
	return views
}

func SumPlanogramAdjustmentView(view *PlanogramAdjustmentView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedCreatedAt), nil
}

// ProbePlanogramAdjustment runs the default retry policy against a probe that succeeds late.
func ProbePlanogramAdjustment() int {
	policy := retry.DefaultPolicy("planogram-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PlanogramAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
