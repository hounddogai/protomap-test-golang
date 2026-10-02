// Package reservation holds the forecast run reservation records of replenishment's forecast run work, and
// the rules, stores, and calculations around them.
package reservation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunReservationStatus where a forecast run reservation is in its life cycle.
type ForecastRunReservationStatus string

const (
	ForecastRunReservationStatusIdle     ForecastRunReservationStatus = "idle"
	ForecastRunReservationStatusWarming  ForecastRunReservationStatus = "warming"
	ForecastRunReservationStatusReady    ForecastRunReservationStatus = "ready"
	ForecastRunReservationStatusDraining ForecastRunReservationStatus = "draining"
	ForecastRunReservationStatusStopped  ForecastRunReservationStatus = "stopped"
)

// ForecastRunReservation is a forecast run reservation. Its code is unique within a tenant.
type ForecastRunReservation struct {
	Code      string
	Label     string
	PromoCode string
	StoreID   string
	Brand     string
	Rate      float64
	Source    string
	Active    bool
	Priority  int
	Status    ForecastRunReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunReservation) IsTerminal() bool {
	switch f.Status {
	case ForecastRunReservationStatusStopped:
		return true
	}
	return false
}

func (f *ForecastRunReservation) CanMoveTo(next ForecastRunReservationStatus) bool {
	switch f.Status {
	case ForecastRunReservationStatusIdle:
		return next == ForecastRunReservationStatusReady
	case ForecastRunReservationStatusWarming:
		return next == ForecastRunReservationStatusDraining || next == ForecastRunReservationStatusStopped
	case ForecastRunReservationStatusReady:
		switch next {
		case ForecastRunReservationStatusDraining:
			return true
		}
		return false
	case ForecastRunReservationStatusDraining:
		switch next {
		case ForecastRunReservationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunReservation) MoveTo(next ForecastRunReservationStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run reservation %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunReservation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Label)
}

func (f *ForecastRunReservation) EffectiveVolume() float64 {
	return math.Round((f.Rate+float64(f.Priority))*100) / 100
}

func (f *ForecastRunReservation) Copy() *ForecastRunReservation {
	return &ForecastRunReservation{
		Code:      f.Code,
		Label:     f.Label,
		PromoCode: f.PromoCode,
		StoreID:   f.StoreID,
		Brand:     f.Brand,
		Rate:      f.Rate,
		Source:    f.Source,
		Active:    f.Active,
		Priority:  f.Priority,
		Status:    f.Status,
	}
}

func (f *ForecastRunReservation) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewForecastRunReservation starts a forecast run reservation in status idle.
func NewForecastRunReservation(code string, label string) *ForecastRunReservation {
	return &ForecastRunReservation{
		Code:      code,
		Label:     label,
		PromoCode: "",
		StoreID:   "",
		Brand:     "",
		Rate:      0.0,
		Source:    "",
		Active:    false,
		Priority:  0,
		Status:    ForecastRunReservationStatusIdle,
	}
}

// ForecastRunReservationRule is a rule a forecast run reservation must pass. Check returns its problems, or
// none.
type ForecastRunReservationRule interface {
	Check(item *ForecastRunReservation) []string
}

type ForecastRunReservationRequiredPromoCodeRule struct {
	Message string
}

var _ ForecastRunReservationRule = (*ForecastRunReservationRequiredPromoCodeRule)(nil)

func (f *ForecastRunReservationRequiredPromoCodeRule) Check(item *ForecastRunReservation) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunReservationAllowedBrandRule struct {
	Allowed []string
}

var _ ForecastRunReservationRule = (*ForecastRunReservationAllowedBrandRule)(nil)

func (f *ForecastRunReservationAllowedBrandRule) Check(item *ForecastRunReservation) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is inconsistent", item.Brand)}
	}
	return []string{}
}

type ForecastRunReservationActiveGuardRule struct {
	Limit float64
}

var _ ForecastRunReservationRule = (*ForecastRunReservationActiveGuardRule)(nil)

func (f *ForecastRunReservationActiveGuardRule) Check(item *ForecastRunReservation) []string {
	if item.Active && item.Rate > f.Limit {
		return []string{fmt.Sprintf("rate %v exceeds %v while active", item.Rate, f.Limit)}
	}
	return []string{}
}

// ForecastRunReservationValidator runs every rule of a forecast run reservation.
type ForecastRunReservationValidator struct {
	Rules []ForecastRunReservationRule
}

func (f *ForecastRunReservationValidator) Validate(item *ForecastRunReservation) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *ForecastRunReservationValidator) RequireValid(item *ForecastRunReservation) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunReservationValidator) ValidateAll(items []*ForecastRunReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunReservationValidator() *ForecastRunReservationValidator {
	return &ForecastRunReservationValidator{
		Rules: []ForecastRunReservationRule{
			&ForecastRunReservationRequiredPromoCodeRule{Message: "forecast run reservation needs an entry"},
			&ForecastRunReservationAllowedBrandRule{Allowed: []string{"primary", "weighted", "scheduled"}},
			&ForecastRunReservationActiveGuardRule{Limit: 5.8},
		},
	}
}

// ForecastRunReservationStep is one step of the forecast run reservation calculation.
type ForecastRunReservationStep interface {
	Describe() string
	Adjust(item *ForecastRunReservation, value float64) float64
}

type SourceForecastRunReservationAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunReservationStep = (*SourceForecastRunReservationAdjuster)(nil)

func (s *SourceForecastRunReservationAdjuster) Describe() string {
	return "by source"
}

func (s *SourceForecastRunReservationAdjuster) Adjust(item *ForecastRunReservation, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingForecastRunReservationAdjuster struct {
	Step float64
}

var _ ForecastRunReservationStep = (*RoundingForecastRunReservationAdjuster)(nil)

func (r *RoundingForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunReservationAdjuster) Adjust(item *ForecastRunReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedForecastRunReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunReservationStep = (*FlaggedForecastRunReservationAdjuster)(nil)

func (f *FlaggedForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunReservationAdjuster) Adjust(item *ForecastRunReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredForecastRunReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunReservationStep = (*TieredForecastRunReservationAdjuster)(nil)

func (tfrra *TieredForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrra.Bounds))
}

func (tfrra *TieredForecastRunReservationAdjuster) Adjust(item *ForecastRunReservation, value float64) float64 {
	for index := range len(tfrra.Bounds) {
		if value <= tfrra.Bounds[index] && index < len(tfrra.Rates) {
			return value * tfrra.Rates[index]
		}
	}
	return value
}

type ForecastRunReservationRateOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunReservationStep = (*ForecastRunReservationRateOffsetAdjuster)(nil)

func (f *ForecastRunReservationRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", f.Weight)
}

func (f *ForecastRunReservationRateOffsetAdjuster) Adjust(item *ForecastRunReservation, value float64) float64 {
	return value + item.Rate*f.Weight
}

type CapForecastRunReservationAdjuster struct {
	Cap float64
}

var _ ForecastRunReservationStep = (*CapForecastRunReservationAdjuster)(nil)

func (c *CapForecastRunReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapForecastRunReservationAdjuster) Adjust(item *ForecastRunReservation, value float64) float64 {
	return min(value, c.Cap)
}

// ForecastRunReservationEngine runs the forecast run reservation steps in order and keeps a trace of each.
type ForecastRunReservationEngine struct {
	Steps   []ForecastRunReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunReservationEngine) Compute(item *ForecastRunReservation) float64 {
	current := item.EffectiveVolume()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunReservationEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunReservationEngine) EvaluateAll(items []*ForecastRunReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultForecastRunReservationEngine(flagsValue *flags.Registry) *ForecastRunReservationEngine {
	return &ForecastRunReservationEngine{
		Steps: []ForecastRunReservationStep{
			&SourceForecastRunReservationAdjuster{
				Factors: map[string]float64{"east": 0.86, "north": 1.28, "south": 0.83},
			},
			&RoundingForecastRunReservationAdjuster{Step: 1.0},
			&FlaggedForecastRunReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-reservation-manual",
				Percent: 2.2,
			},
			&TieredForecastRunReservationAdjuster{
				Bounds: []float64{940.0, 4033.0, 6880.0},
				Rates:  []float64{1.01, 1.19, 1.13},
			},
			&ForecastRunReservationRateOffsetAdjuster{Weight: 1.46},
			&CapForecastRunReservationAdjuster{Cap: 42156.0},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 81500.7,
	}
}

// ClassifyForecastRunReservation names the band a forecast run reservation score falls in.
func ClassifyForecastRunReservation(score float64) string {
	if score < 53.8 {
		return "minimal"
	}
	if score < 69.7 {
		return "medium"
	}
	if score < 82.1 {
		return "ok"
	}
	return "low"
}

// ProbeForecastRunReservation runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunReservation() int {
	policy := retry.DefaultPolicy("forecast-run-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
