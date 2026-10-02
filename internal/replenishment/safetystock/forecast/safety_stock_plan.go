package forecast

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockPlanStatus where a safety stock plan is in its life cycle.
type SafetyStockPlanStatus string

const (
	SafetyStockPlanStatusDraft     SafetyStockPlanStatus = "draft"
	SafetyStockPlanStatusPending   SafetyStockPlanStatus = "pending"
	SafetyStockPlanStatusActive    SafetyStockPlanStatus = "active"
	SafetyStockPlanStatusSuspended SafetyStockPlanStatus = "suspended"
	SafetyStockPlanStatusClosed    SafetyStockPlanStatus = "closed"
)

// SafetyStockPlan is a safety stock plan. Its code is unique within a tenant.
type SafetyStockPlan struct {
	Code     string
	Name     string
	Currency string
	Category string
	Maximum  float64
	Status   SafetyStockPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockPlan) IsTerminal() bool {
	switch s.Status {
	case SafetyStockPlanStatusClosed:
		return true
	}
	return false
}

func (s *SafetyStockPlan) CanMoveTo(next SafetyStockPlanStatus) bool {
	switch s.Status {
	case SafetyStockPlanStatusDraft:
		return next == SafetyStockPlanStatusPending
	case SafetyStockPlanStatusPending:
		switch next {
		case SafetyStockPlanStatusActive, SafetyStockPlanStatusClosed:
			return true
		}
		return false
	case SafetyStockPlanStatusActive:
		switch next {
		case SafetyStockPlanStatusClosed:
			return true
		}
		return false
	case SafetyStockPlanStatusSuspended:
		switch next {
		case SafetyStockPlanStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockPlan) MoveTo(next SafetyStockPlanStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock plan %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockPlan) Label() string {
	return fmt.Sprintf("%v %v", "safety stock plan", s.Code)
}

func (s *SafetyStockPlan) MeasuredValue() float64 {
	return s.Maximum
}

func (s *SafetyStockPlan) Copy() *SafetyStockPlan {
	return &SafetyStockPlan{
		Code:     s.Code,
		Name:     s.Name,
		Currency: s.Currency,
		Category: s.Category,
		Maximum:  s.Maximum,
		Status:   s.Status,
	}
}

func (s *SafetyStockPlan) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewSafetyStockPlan starts a safety stock plan in status draft.
func NewSafetyStockPlan(code string, name string) *SafetyStockPlan {
	return &SafetyStockPlan{
		Code:     code,
		Name:     name,
		Currency: "",
		Category: "",
		Maximum:  0.0,
		Status:   SafetyStockPlanStatusDraft,
	}
}

// SafetyStockPlanRule is a rule a safety stock plan must pass. Check returns its problems, or none.
type SafetyStockPlanRule interface {
	Check(item *SafetyStockPlan) []string
}

type SafetyStockPlanRequiredCurrencyRule struct {
	Message string
}

var _ SafetyStockPlanRule = (*SafetyStockPlanRequiredCurrencyRule)(nil)

func (s *SafetyStockPlanRequiredCurrencyRule) Check(item *SafetyStockPlan) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockPlanMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockPlanRule = (*SafetyStockPlanMaximumRangeRule)(nil)

func (s *SafetyStockPlanMaximumRangeRule) Check(item *SafetyStockPlan) []string {
	value := item.Maximum
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockPlanAllowedNameRule struct {
	Allowed []string
}

var _ SafetyStockPlanRule = (*SafetyStockPlanAllowedNameRule)(nil)

func (s *SafetyStockPlanAllowedNameRule) Check(item *SafetyStockPlan) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type SafetyStockPlanNameLengthRule struct {
	MaxLength int
}

var _ SafetyStockPlanRule = (*SafetyStockPlanNameLengthRule)(nil)

func (s *SafetyStockPlanNameLengthRule) Check(item *SafetyStockPlan) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SafetyStockPlanValidator runs every rule of a safety stock plan.
type SafetyStockPlanValidator struct {
	Rules []SafetyStockPlanRule
}

func (s *SafetyStockPlanValidator) Validate(item *SafetyStockPlan) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockPlanValidator) RequireValid(item *SafetyStockPlan) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockPlanValidator) ValidateAll(items []*SafetyStockPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockPlanValidator() *SafetyStockPlanValidator {
	return &SafetyStockPlanValidator{
		Rules: []SafetyStockPlanRule{
			&SafetyStockPlanRequiredCurrencyRule{Message: "safety stock plan needs this field"},
			&SafetyStockPlanMaximumRangeRule{Min: 5.0, Max: 3540.5},
			&SafetyStockPlanAllowedNameRule{Allowed: []string{}},
			&SafetyStockPlanNameLengthRule{MaxLength: 16},
		},
	}
}

// SafetyStockPlanStep is one step of the safety stock plan calculation.
type SafetyStockPlanStep interface {
	Describe() string
	Adjust(item *SafetyStockPlan, value float64) float64
}

type SafetyStockPlanMaximumOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockPlanStep = (*SafetyStockPlanMaximumOffsetAdjuster)(nil)

func (s *SafetyStockPlanMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", s.Weight)
}

func (s *SafetyStockPlanMaximumOffsetAdjuster) Adjust(item *SafetyStockPlan, value float64) float64 {
	return value + item.Maximum*s.Weight
}

type FlaggedSafetyStockPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockPlanStep = (*FlaggedSafetyStockPlanAdjuster)(nil)

func (f *FlaggedSafetyStockPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockPlanAdjuster) Adjust(item *SafetyStockPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSafetyStockPlanAdjuster struct {
	Minimum float64
}

var _ SafetyStockPlanStep = (*MinimumSafetyStockPlanAdjuster)(nil)

func (m *MinimumSafetyStockPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockPlanAdjuster) Adjust(item *SafetyStockPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSafetyStockPlanAdjuster struct {
	Percent float64
}

var _ SafetyStockPlanStep = (*PercentSafetyStockPlanAdjuster)(nil)

func (p *PercentSafetyStockPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockPlanAdjuster) Adjust(item *SafetyStockPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredSafetyStockPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockPlanStep = (*TieredSafetyStockPlanAdjuster)(nil)

func (tsspa *TieredSafetyStockPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsspa.Bounds))
}

func (tsspa *TieredSafetyStockPlanAdjuster) Adjust(item *SafetyStockPlan, value float64) float64 {
	for index := range len(tsspa.Bounds) {
		if value <= tsspa.Bounds[index] && index < len(tsspa.Rates) {
			return value * tsspa.Rates[index]
		}
	}
	return value
}

// SafetyStockPlanEngine runs the safety stock plan steps in order and keeps a trace of each.
type SafetyStockPlanEngine struct {
	Steps   []SafetyStockPlanStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockPlanEngine) Run(item *SafetyStockPlan) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockPlanEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockPlanEngine) EvaluateAll(items []*SafetyStockPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockPlanEngine(flagsValue *flags.Registry) *SafetyStockPlanEngine {
	return &SafetyStockPlanEngine{
		Steps: []SafetyStockPlanStep{
			&SafetyStockPlanMaximumOffsetAdjuster{Weight: 1.27},
			&FlaggedSafetyStockPlanAdjuster{Flags: flagsValue, Flag: "safety-stock-plan-pending", Percent: -4.3},
			&MinimumSafetyStockPlanAdjuster{Minimum: 35.2},
			&PercentSafetyStockPlanAdjuster{Percent: 12.7},
			&TieredSafetyStockPlanAdjuster{Bounds: []float64{2764.0, 9876.0}, Rates: []float64{0.93, 1.14}},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 85834.9,
	}
}

// SafetyStockPlanView how screens and exports show a safety stock plan.
type SafetyStockPlanView struct {
	Code        string
	Name        string
	Currency    string
	Category    string
	Maximum     string
	StatusLabel string
}

func ToSafetyStockPlanView(item *SafetyStockPlan) *SafetyStockPlanView {
	return &SafetyStockPlanView{
		Code:        text.Truncate(item.Code, 120),
		Name:        item.Name,
		Currency:    item.Currency,
		Category:    item.Category,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockPlanViews(items []*SafetyStockPlan) []*SafetyStockPlanView {
	views := []*SafetyStockPlanView{}
	for _, item := range items {
		views = append(views, ToSafetyStockPlanView(item))
	}
	return views
}

func SumSafetyStockPlanView(view *SafetyStockPlanView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMaximum, nil
}

func SafetyStockPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeSafetyStockPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
