// Package reservation holds the rebate reservation records of vendorhub's rebate work, and the rules, stores,
// and calculations around them.
package reservation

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

// RebateReservationStatus where a rebate reservation is in its life cycle.
type RebateReservationStatus string

const (
	RebateReservationStatusDraft     RebateReservationStatus = "draft"
	RebateReservationStatusPending   RebateReservationStatus = "pending"
	RebateReservationStatusActive    RebateReservationStatus = "active"
	RebateReservationStatusSuspended RebateReservationStatus = "suspended"
	RebateReservationStatusClosed    RebateReservationStatus = "closed"
)

// RebateReservation is one rebate reservation, with what the planners need to act on it.
type RebateReservation struct {
	Code         string
	Name         string
	Locale       string
	Ratio        float64
	TaxCode      string
	Label        string
	EndsAt       int
	Cost         float64
	LeadTimeDays int
	Sequence     int
	Priority     int
	Status       RebateReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateReservation) IsTerminal() bool {
	switch r.Status {
	case RebateReservationStatusClosed:
		return true
	}
	return false
}

func (r *RebateReservation) CanMoveTo(next RebateReservationStatus) bool {
	switch r.Status {
	case RebateReservationStatusDraft:
		switch next {
		case RebateReservationStatusClosed:
			return true
		}
		return false
	case RebateReservationStatusPending:
		return next == RebateReservationStatusActive || next == RebateReservationStatusClosed
	case RebateReservationStatusActive:
		switch next {
		case RebateReservationStatusSuspended:
			return true
		}
		return false
	case RebateReservationStatusSuspended:
		switch next {
		case RebateReservationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RebateReservation) MoveTo(next RebateReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RebateReservation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RebateReservation) WeightedExposure() float64 {
	return math.Round((float64(r.Priority)+float64(r.Sequence))*100) / 100
}

func (r *RebateReservation) Copy() *RebateReservation {
	return &RebateReservation{
		Code:         r.Code,
		Name:         r.Name,
		Locale:       r.Locale,
		Ratio:        r.Ratio,
		TaxCode:      r.TaxCode,
		Label:        r.Label,
		EndsAt:       r.EndsAt,
		Cost:         r.Cost,
		LeadTimeDays: r.LeadTimeDays,
		Sequence:     r.Sequence,
		Priority:     r.Priority,
		Status:       r.Status,
	}
}

func (r *RebateReservation) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRebateReservation starts a rebate reservation in status draft.
func NewRebateReservation(code string, name string) *RebateReservation {
	return &RebateReservation{
		Code:         code,
		Name:         name,
		Locale:       "",
		Ratio:        0.0,
		TaxCode:      "",
		Label:        "",
		EndsAt:       0,
		Cost:         0.0,
		LeadTimeDays: 0,
		Sequence:     0,
		Priority:     0,
		Status:       RebateReservationStatusDraft,
	}
}

// RebateReservationRule is a rule a rebate reservation must pass. Check returns its problems, or none.
type RebateReservationRule interface {
	Check(item *RebateReservation) []string
}

type RebateReservationRequiredCodeRule struct {
	Message string
}

var _ RebateReservationRule = (*RebateReservationRequiredCodeRule)(nil)

func (r *RebateReservationRequiredCodeRule) Check(item *RebateReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateReservationRequiredNameRule struct {
	Message string
}

var _ RebateReservationRule = (*RebateReservationRequiredNameRule)(nil)

func (r *RebateReservationRequiredNameRule) Check(item *RebateReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateReservationRatioRangeRule struct {
	Min float64
	Max float64
}

var _ RebateReservationRule = (*RebateReservationRatioRangeRule)(nil)

func (r *RebateReservationRatioRangeRule) Check(item *RebateReservation) []string {
	value := item.Ratio
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, r.Max))
	}
	return problems
}

// RebateReservationValidator runs every rule of a rebate reservation.
type RebateReservationValidator struct {
	Rules []RebateReservationRule
}

func (r *RebateReservationValidator) Validate(item *RebateReservation) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateReservationValidator) RequireValid(item *RebateReservation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateReservationValidator) ValidateAll(items []*RebateReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateReservationValidator() *RebateReservationValidator {
	return &RebateReservationValidator{
		Rules: []RebateReservationRule{
			&RebateReservationRequiredCodeRule{Message: "rebate reservation needs a value"},
			&RebateReservationRequiredNameRule{Message: "rebate reservation needs this field"},
			&RebateReservationRatioRangeRule{Min: 0.0, Max: 1189.4},
		},
	}
}

// RebateReservationModifier is one step of the rebate reservation calculation.
type RebateReservationModifier interface {
	Describe() string
	Adjust(item *RebateReservation, value float64) float64
}

type PercentRebateReservationAdjuster struct {
	Percent float64
}

var _ RebateReservationModifier = (*PercentRebateReservationAdjuster)(nil)

func (p *PercentRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateReservationAdjuster) Adjust(item *RebateReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRebateReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateReservationModifier = (*TieredRebateReservationAdjuster)(nil)

func (trra *TieredRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trra.Bounds))
}

func (trra *TieredRebateReservationAdjuster) Adjust(item *RebateReservation, value float64) float64 {
	for index := range len(trra.Bounds) {
		if value <= trra.Bounds[index] && index < len(trra.Rates) {
			return value * trra.Rates[index]
		}
	}
	return value
}

type LocaleRebateReservationAdjuster struct {
	Factors map[string]float64
}

var _ RebateReservationModifier = (*LocaleRebateReservationAdjuster)(nil)

func (l *LocaleRebateReservationAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleRebateReservationAdjuster) Adjust(item *RebateReservation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRebateReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateReservationModifier = (*FlaggedRebateReservationAdjuster)(nil)

func (f *FlaggedRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateReservationAdjuster) Adjust(item *RebateReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRebateReservationAdjuster struct {
	Cap float64
}

var _ RebateReservationModifier = (*CapRebateReservationAdjuster)(nil)

func (c *CapRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateReservationAdjuster) Adjust(item *RebateReservation, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRebateReservationAdjuster struct {
	Step float64
}

var _ RebateReservationModifier = (*RoundingRebateReservationAdjuster)(nil)

func (r *RoundingRebateReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateReservationAdjuster) Adjust(item *RebateReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RebateReservationEngine runs the rebate reservation steps in order and keeps a trace of each.
type RebateReservationEngine struct {
	Steps   []RebateReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateReservationEngine) Price(item *RebateReservation) float64 {
	current := item.WeightedExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateReservationEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateReservationEngine) EvaluateAll(items []*RebateReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebateReservationEngine(flagsValue *flags.Registry) *RebateReservationEngine {
	return &RebateReservationEngine{
		Steps: []RebateReservationModifier{
			&PercentRebateReservationAdjuster{Percent: -8.1},
			&TieredRebateReservationAdjuster{Bounds: []float64{7604.0, 9961.0}, Rates: []float64{1.13, 1.0}},
			&LocaleRebateReservationAdjuster{
				Factors: map[string]float64{"west": 0.95, "east": 0.91, "north": 0.82},
			},
			&FlaggedRebateReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "rebate-reservation-global",
				Percent: 7.9,
			},
			&CapRebateReservationAdjuster{Cap: 47875.0},
			&RoundingRebateReservationAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 94712.3,
	}
}

// RebateReservationView how screens and exports show a rebate reservation.
type RebateReservationView struct {
	Code         string
	Name         string
	LocaleText   string
	Ratio        string
	TaxCode      string
	LabelText    string
	EndsAt       string
	Cost         string
	LeadTimeDays string
	Sequence     string
	PriorityText string
	StatusLabel  string
}

func ToRebateReservationView(item *RebateReservation) *RebateReservationView {
	return &RebateReservationView{
		Code:         item.Code,
		Name:         item.Name,
		LocaleText:   text.Truncate(item.Locale, 40),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		TaxCode:      item.TaxCode,
		LabelText:    item.Label,
		EndsAt:       strconv.Itoa(item.EndsAt),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Sequence:     strconv.Itoa(item.Sequence),
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRebateReservationViews(items []*RebateReservation) []*RebateReservationView {
	views := []*RebateReservationView{}
	for _, item := range items {
		views = append(views, ToRebateReservationView(item))
	}
	return views
}

func SumRebateReservationView(view *RebateReservationView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedRatio + float64(parsedEndsAt) + parsedCost, nil
}

// ProbeRebateReservation runs the default retry policy against a probe that succeeds late.
func ProbeRebateReservation() int {
	policy := retry.DefaultPolicy("rebate-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeRebateReservationCode puts a rebate reservation code in its canonical RR- form.
func NormalizeRebateReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RR-") {
		return clean
	}
	return fmt.Sprintf("RR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
