// Package agreement holds the adaptive task agreement records of storeops's task work, and the rules, stores,
// and calculations around them.
package agreement

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveTaskAgreementStatus where a adaptive task agreement is in its life cycle.
type AdaptiveTaskAgreementStatus string

const (
	AdaptiveTaskAgreementStatusNew     AdaptiveTaskAgreementStatus = "new"
	AdaptiveTaskAgreementStatusQueued  AdaptiveTaskAgreementStatus = "queued"
	AdaptiveTaskAgreementStatusRunning AdaptiveTaskAgreementStatus = "running"
	AdaptiveTaskAgreementStatusDone    AdaptiveTaskAgreementStatus = "done"
	AdaptiveTaskAgreementStatusFailed  AdaptiveTaskAgreementStatus = "failed"
)

// AdaptiveTaskAgreement is a adaptive task agreement as the task team keeps it.
type AdaptiveTaskAgreement struct {
	Code            string
	Name            string
	Archived        bool
	Sequence        int
	OwnerID         string
	Cost            float64
	PromoCode       string
	DurationMinutes int
	CreatedAt       int
	Region          string
	Status          AdaptiveTaskAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveTaskAgreement) IsTerminal() bool {
	switch a.Status {
	case AdaptiveTaskAgreementStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveTaskAgreement) CanMoveTo(next AdaptiveTaskAgreementStatus) bool {
	switch a.Status {
	case AdaptiveTaskAgreementStatusNew:
		switch next {
		case AdaptiveTaskAgreementStatusFailed:
			return true
		}
		return false
	case AdaptiveTaskAgreementStatusQueued:
		return next == AdaptiveTaskAgreementStatusRunning
	case AdaptiveTaskAgreementStatusRunning:
		return next == AdaptiveTaskAgreementStatusDone || next == AdaptiveTaskAgreementStatusFailed
	case AdaptiveTaskAgreementStatusDone:
		return next == AdaptiveTaskAgreementStatusFailed
	}
	return false
}

func (a *AdaptiveTaskAgreement) MoveTo(next AdaptiveTaskAgreementStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive task agreement %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveTaskAgreement) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AdaptiveTaskAgreement) EffectiveVolume() float64 {
	return math.Round(a.Cost*float64(a.Sequence)*100) / 100
}

func (a *AdaptiveTaskAgreement) Copy() *AdaptiveTaskAgreement {
	return &AdaptiveTaskAgreement{
		Code:            a.Code,
		Name:            a.Name,
		Archived:        a.Archived,
		Sequence:        a.Sequence,
		OwnerID:         a.OwnerID,
		Cost:            a.Cost,
		PromoCode:       a.PromoCode,
		DurationMinutes: a.DurationMinutes,
		CreatedAt:       a.CreatedAt,
		Region:          a.Region,
		Status:          a.Status,
	}
}

func (a *AdaptiveTaskAgreement) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAdaptiveTaskAgreement starts a adaptive task agreement in status new.
func NewAdaptiveTaskAgreement(code string, name string) *AdaptiveTaskAgreement {
	return &AdaptiveTaskAgreement{
		Code:            code,
		Name:            name,
		Archived:        false,
		Sequence:        0,
		OwnerID:         "",
		Cost:            0.0,
		PromoCode:       "",
		DurationMinutes: 0,
		CreatedAt:       0,
		Region:          "",
		Status:          AdaptiveTaskAgreementStatusNew,
	}
}

// AdaptiveTaskAgreementRule is a rule a adaptive task agreement must pass. Check returns its problems, or
// none.
type AdaptiveTaskAgreementRule interface {
	Check(item *AdaptiveTaskAgreement) []string
}

type AdaptiveTaskAgreementPromoCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveTaskAgreementRule = (*AdaptiveTaskAgreementPromoCodeLengthRule)(nil)

func (a *AdaptiveTaskAgreementPromoCodeLengthRule) Check(item *AdaptiveTaskAgreement) []string {
	size := len(item.PromoCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveTaskAgreementNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveTaskAgreementRule = (*AdaptiveTaskAgreementNameLengthRule)(nil)

func (a *AdaptiveTaskAgreementNameLengthRule) Check(item *AdaptiveTaskAgreement) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveTaskAgreementRequiredNameRule struct {
	Message string
}

var _ AdaptiveTaskAgreementRule = (*AdaptiveTaskAgreementRequiredNameRule)(nil)

func (a *AdaptiveTaskAgreementRequiredNameRule) Check(item *AdaptiveTaskAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveTaskAgreementArchivedGuardRule struct {
	Limit int
}

var _ AdaptiveTaskAgreementRule = (*AdaptiveTaskAgreementArchivedGuardRule)(nil)

func (a *AdaptiveTaskAgreementArchivedGuardRule) Check(item *AdaptiveTaskAgreement) []string {
	if item.Archived && item.Sequence > a.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while archived", item.Sequence, a.Limit)}
	}
	return []string{}
}

// AdaptiveTaskAgreementValidator runs every rule of a adaptive task agreement.
type AdaptiveTaskAgreementValidator struct {
	Rules []AdaptiveTaskAgreementRule
}

func (a *AdaptiveTaskAgreementValidator) Validate(item *AdaptiveTaskAgreement) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveTaskAgreementValidator) RequireValid(item *AdaptiveTaskAgreement) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveTaskAgreementValidator) ValidateAll(items []*AdaptiveTaskAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveTaskAgreementValidator() *AdaptiveTaskAgreementValidator {
	return &AdaptiveTaskAgreementValidator{
		Rules: []AdaptiveTaskAgreementRule{
			&AdaptiveTaskAgreementPromoCodeLengthRule{MaxLength: 255},
			&AdaptiveTaskAgreementNameLengthRule{MaxLength: 64},
			&AdaptiveTaskAgreementRequiredNameRule{Message: "adaptive task agreement needs this field"},
			&AdaptiveTaskAgreementArchivedGuardRule{Limit: 64},
		},
	}
}

// AdaptiveTaskAgreementStep is one step of the adaptive task agreement calculation.
type AdaptiveTaskAgreementStep interface {
	Describe() string
	Adjust(item *AdaptiveTaskAgreement, value float64) float64
}

type RegionAdaptiveTaskAgreementAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveTaskAgreementStep = (*RegionAdaptiveTaskAgreementAdjuster)(nil)

func (r *RegionAdaptiveTaskAgreementAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAdaptiveTaskAgreementAdjuster) Adjust(item *AdaptiveTaskAgreement, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAdaptiveTaskAgreementAdjuster struct {
	Percent float64
}

var _ AdaptiveTaskAgreementStep = (*PercentAdaptiveTaskAgreementAdjuster)(nil)

func (p *PercentAdaptiveTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveTaskAgreementAdjuster) Adjust(item *AdaptiveTaskAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumAdaptiveTaskAgreementAdjuster struct {
	Minimum float64
}

var _ AdaptiveTaskAgreementStep = (*MinimumAdaptiveTaskAgreementAdjuster)(nil)

func (m *MinimumAdaptiveTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveTaskAgreementAdjuster) Adjust(item *AdaptiveTaskAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredAdaptiveTaskAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveTaskAgreementStep = (*TieredAdaptiveTaskAgreementAdjuster)(nil)

func (tataa *TieredAdaptiveTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tataa.Bounds))
}

func (tataa *TieredAdaptiveTaskAgreementAdjuster) Adjust(item *AdaptiveTaskAgreement, value float64) float64 {
	for index := range len(tataa.Bounds) {
		if value <= tataa.Bounds[index] && index < len(tataa.Rates) {
			return value * tataa.Rates[index]
		}
	}
	return value
}

// AdaptiveTaskAgreementEngine runs the adaptive task agreement steps in order and keeps a trace of each.
type AdaptiveTaskAgreementEngine struct {
	Steps   []AdaptiveTaskAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveTaskAgreementEngine) Price(item *AdaptiveTaskAgreement) float64 {
	current := item.EffectiveVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveTaskAgreementEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveTaskAgreementEngine) EvaluateAll(items []*AdaptiveTaskAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveTaskAgreementEngine() *AdaptiveTaskAgreementEngine {
	return &AdaptiveTaskAgreementEngine{
		Steps: []AdaptiveTaskAgreementStep{
			&RegionAdaptiveTaskAgreementAdjuster{Factors: map[string]float64{"central": 1.35, "online": 0.95}},
			&PercentAdaptiveTaskAgreementAdjuster{Percent: 9.4},
			&MinimumAdaptiveTaskAgreementAdjuster{Minimum: 42.7},
			&TieredAdaptiveTaskAgreementAdjuster{
				Bounds: []float64{1240.0, 4849.0},
				Rates:  []float64{1.12, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 46068.1,
	}
}

func AdaptiveTaskAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.25
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func AdaptiveTaskAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeAdaptiveTaskAgreement runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveTaskAgreement() int {
	policy := retry.DefaultPolicy("adaptive-task-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// AdaptiveTaskAgreementBudgetFit counts how many amounts fit in a budget of 19368.0, in order.
func AdaptiveTaskAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19368.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
