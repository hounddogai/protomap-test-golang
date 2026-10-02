// Package variance holds the onboarding variance records of vendorhub's onboarding work, and the rules,
// stores, and calculations around them.
package variance

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingVarianceStatus where a onboarding variance is in its life cycle.
type OnboardingVarianceStatus string

const (
	OnboardingVarianceStatusPlanned    OnboardingVarianceStatus = "planned"
	OnboardingVarianceStatusScheduled  OnboardingVarianceStatus = "scheduled"
	OnboardingVarianceStatusInProgress OnboardingVarianceStatus = "in_progress"
	OnboardingVarianceStatusCompleted  OnboardingVarianceStatus = "completed"
	OnboardingVarianceStatusCancelled  OnboardingVarianceStatus = "cancelled"
)

// OnboardingVariance is a onboarding variance as the onboarding team keeps it.
type OnboardingVariance struct {
	Code     string
	Label    string
	Source   string
	Region   string
	Visible  bool
	Quantity int
	Status   OnboardingVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingVariance) IsTerminal() bool {
	switch o.Status {
	case OnboardingVarianceStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingVariance) CanMoveTo(next OnboardingVarianceStatus) bool {
	switch o.Status {
	case OnboardingVarianceStatusPlanned:
		return next == OnboardingVarianceStatusScheduled || next == OnboardingVarianceStatusInProgress
	case OnboardingVarianceStatusScheduled:
		switch next {
		case OnboardingVarianceStatusInProgress:
			return true
		}
		return false
	case OnboardingVarianceStatusInProgress:
		return next == OnboardingVarianceStatusCompleted
	case OnboardingVarianceStatusCompleted:
		switch next {
		case OnboardingVarianceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingVariance) MoveTo(next OnboardingVarianceStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding variance %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingVariance) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OnboardingVariance) MeasuredValue() float64 {
	return float64(o.Quantity)
}

func (o *OnboardingVariance) Copy() *OnboardingVariance {
	return &OnboardingVariance{
		Code:     o.Code,
		Label:    o.Label,
		Source:   o.Source,
		Region:   o.Region,
		Visible:  o.Visible,
		Quantity: o.Quantity,
		Status:   o.Status,
	}
}

func (o *OnboardingVariance) GroupKey() string {
	return text.Normalize(o.Source)
}

// NewOnboardingVariance starts a onboarding variance in status planned.
func NewOnboardingVariance(code string, label string) *OnboardingVariance {
	return &OnboardingVariance{
		Code:     code,
		Label:    label,
		Source:   "",
		Region:   "",
		Visible:  false,
		Quantity: 0,
		Status:   OnboardingVarianceStatusPlanned,
	}
}

// OnboardingVarianceRule is a rule a onboarding variance must pass. Check returns its problems, or none.
type OnboardingVarianceRule interface {
	Check(item *OnboardingVariance) []string
}

type OnboardingVarianceRequiredSourceRule struct {
	Message string
}

var _ OnboardingVarianceRule = (*OnboardingVarianceRequiredSourceRule)(nil)

func (o *OnboardingVarianceRequiredSourceRule) Check(item *OnboardingVariance) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingVarianceVisibleGuardRule struct {
	Limit int
}

var _ OnboardingVarianceRule = (*OnboardingVarianceVisibleGuardRule)(nil)

func (o *OnboardingVarianceVisibleGuardRule) Check(item *OnboardingVariance) []string {
	if item.Visible && item.Quantity > o.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while visible", item.Quantity, o.Limit)}
	}
	return []string{}
}

type OnboardingVarianceQuantityRangeRule struct {
	Min int
	Max int
}

var _ OnboardingVarianceRule = (*OnboardingVarianceQuantityRangeRule)(nil)

func (o *OnboardingVarianceQuantityRangeRule) Check(item *OnboardingVariance) []string {
	value := item.Quantity
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingVarianceCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingVarianceRule = (*OnboardingVarianceCodeLengthRule)(nil)

func (o *OnboardingVarianceCodeLengthRule) Check(item *OnboardingVariance) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingVarianceSourceLengthRule struct {
	MaxLength int
}

var _ OnboardingVarianceRule = (*OnboardingVarianceSourceLengthRule)(nil)

func (o *OnboardingVarianceSourceLengthRule) Check(item *OnboardingVariance) []string {
	size := len(item.Source)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingVarianceAllowedSourceRule struct {
	Allowed []string
}

var _ OnboardingVarianceRule = (*OnboardingVarianceAllowedSourceRule)(nil)

func (o *OnboardingVarianceAllowedSourceRule) Check(item *OnboardingVariance) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is below minimum", item.Source)}
	}
	return []string{}
}

// OnboardingVarianceValidator runs every rule of a onboarding variance.
type OnboardingVarianceValidator struct {
	Rules []OnboardingVarianceRule
}

func (o *OnboardingVarianceValidator) Validate(item *OnboardingVariance) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingVarianceValidator) RequireValid(item *OnboardingVariance) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingVarianceValidator) ValidateAll(items []*OnboardingVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingVarianceValidator() *OnboardingVarianceValidator {
	return &OnboardingVarianceValidator{
		Rules: []OnboardingVarianceRule{
			&OnboardingVarianceRequiredSourceRule{Message: "onboarding variance needs a value"},
			&OnboardingVarianceVisibleGuardRule{Limit: 3600},
			&OnboardingVarianceQuantityRangeRule{Min: 255, Max: 1000},
			&OnboardingVarianceCodeLengthRule{MaxLength: 64},
			&OnboardingVarianceSourceLengthRule{MaxLength: 80},
			&OnboardingVarianceAllowedSourceRule{Allowed: []string{"global"}},
		},
	}
}

// OnboardingVarianceAdjuster is one step of the onboarding variance calculation.
type OnboardingVarianceAdjuster interface {
	Describe() string
	Adjust(item *OnboardingVariance, value float64) float64
}

type MinimumOnboardingVarianceAdjuster struct {
	Minimum float64
}

var _ OnboardingVarianceAdjuster = (*MinimumOnboardingVarianceAdjuster)(nil)

func (m *MinimumOnboardingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingVarianceAdjuster) Adjust(item *OnboardingVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentOnboardingVarianceAdjuster struct {
	Percent float64
}

var _ OnboardingVarianceAdjuster = (*PercentOnboardingVarianceAdjuster)(nil)

func (p *PercentOnboardingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingVarianceAdjuster) Adjust(item *OnboardingVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceOnboardingVarianceAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingVarianceAdjuster = (*SourceOnboardingVarianceAdjuster)(nil)

func (s *SourceOnboardingVarianceAdjuster) Describe() string {
	return "by source"
}

func (s *SourceOnboardingVarianceAdjuster) Adjust(item *OnboardingVariance, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOnboardingVarianceAdjuster struct {
	Cap float64
}

var _ OnboardingVarianceAdjuster = (*CapOnboardingVarianceAdjuster)(nil)

func (c *CapOnboardingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingVarianceAdjuster) Adjust(item *OnboardingVariance, value float64) float64 {
	return min(value, c.Cap)
}

type OnboardingVarianceQuantityOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingVarianceAdjuster = (*OnboardingVarianceQuantityOffsetAdjuster)(nil)

func (o *OnboardingVarianceQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", o.Weight)
}

func (o *OnboardingVarianceQuantityOffsetAdjuster) Adjust(item *OnboardingVariance, value float64) float64 {
	return value + float64(item.Quantity)*o.Weight
}

type TieredOnboardingVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingVarianceAdjuster = (*TieredOnboardingVarianceAdjuster)(nil)

func (tova *TieredOnboardingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tova.Bounds))
}

func (tova *TieredOnboardingVarianceAdjuster) Adjust(item *OnboardingVariance, value float64) float64 {
	for index := range len(tova.Bounds) {
		if value <= tova.Bounds[index] && index < len(tova.Rates) {
			return value * tova.Rates[index]
		}
	}
	return value
}

// OnboardingVarianceEngine runs the onboarding variance steps in order and keeps a trace of each.
type OnboardingVarianceEngine struct {
	Steps   []OnboardingVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingVarianceEngine) Evaluate(item *OnboardingVariance) float64 {
	current := item.MeasuredValue()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OnboardingVarianceEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingVarianceEngine) EvaluateAll(items []*OnboardingVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingVarianceEngine() *OnboardingVarianceEngine {
	return &OnboardingVarianceEngine{
		Steps: []OnboardingVarianceAdjuster{
			&MinimumOnboardingVarianceAdjuster{Minimum: 45.6},
			&PercentOnboardingVarianceAdjuster{Percent: -17.9},
			&SourceOnboardingVarianceAdjuster{
				Factors: map[string]float64{"north": 1.14, "retail": 1.3, "online": 1.02},
			},
			&CapOnboardingVarianceAdjuster{Cap: 14734.0},
			&OnboardingVarianceQuantityOffsetAdjuster{Weight: 1.12},
			&TieredOnboardingVarianceAdjuster{
				Bounds: []float64{2846.0, 3253.0, 3708.0},
				Rates:  []float64{1.17, 0.98, 1.16},
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 31010.1,
	}
}

// OnboardingVarianceView how screens and exports show a onboarding variance.
type OnboardingVarianceView struct {
	Code        string
	Label       string
	SourceText  string
	RegionText  string
	Visible     string
	Quantity    string
	StatusLabel string
}

func ToOnboardingVarianceView(item *OnboardingVariance) *OnboardingVarianceView {
	return &OnboardingVarianceView{
		Code:        item.Code,
		Label:       item.Label,
		SourceText:  item.Source,
		RegionText:  item.Region,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingVarianceViews(items []*OnboardingVariance) []*OnboardingVarianceView {
	views := []*OnboardingVarianceView{}
	for _, item := range items {
		views = append(views, ToOnboardingVarianceView(item))
	}
	return views
}

func SumOnboardingVarianceView(view *OnboardingVarianceView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// ProbeOnboardingVariance runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingVariance() int {
	policy := retry.DefaultPolicy("onboarding-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeOnboardingVarianceCode puts a onboarding variance code in its canonical OV- form.
func NormalizeOnboardingVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OV-") {
		return clean
	}
	return fmt.Sprintf("OV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeOnboardingVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OnboardingVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
