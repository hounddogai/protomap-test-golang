// Package preference holds the funnel preference records of insights's funnel work, and the rules, stores,
// and calculations around them.
package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelPreferenceStatus where a funnel preference is in its life cycle.
type FunnelPreferenceStatus string

const (
	FunnelPreferenceStatusIdle     FunnelPreferenceStatus = "idle"
	FunnelPreferenceStatusWarming  FunnelPreferenceStatus = "warming"
	FunnelPreferenceStatusReady    FunnelPreferenceStatus = "ready"
	FunnelPreferenceStatusDraining FunnelPreferenceStatus = "draining"
	FunnelPreferenceStatusStopped  FunnelPreferenceStatus = "stopped"
)

// FunnelPreference is a funnel preference. Its code is unique within a tenant.
type FunnelPreference struct {
	Code       string
	Label      string
	Attempts   int
	Score      float64
	StartsAt   int
	FloorValue float64
	Status     FunnelPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelPreference) IsTerminal() bool {
	switch f.Status {
	case FunnelPreferenceStatusStopped:
		return true
	}
	return false
}

func (f *FunnelPreference) CanMoveTo(next FunnelPreferenceStatus) bool {
	switch f.Status {
	case FunnelPreferenceStatusIdle:
		return next == FunnelPreferenceStatusStopped
	case FunnelPreferenceStatusWarming:
		return next == FunnelPreferenceStatusDraining
	case FunnelPreferenceStatusReady:
		return next == FunnelPreferenceStatusDraining
	case FunnelPreferenceStatusDraining:
		switch next {
		case FunnelPreferenceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelPreference) MoveTo(next FunnelPreferenceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel preference %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelPreference) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FunnelPreference) ProjectedLoad() float64 {
	return math.Round((float64(f.Attempts)+f.FloorValue)*100) / 100
}

func (f *FunnelPreference) Copy() *FunnelPreference {
	return &FunnelPreference{
		Code:       f.Code,
		Label:      f.Label,
		Attempts:   f.Attempts,
		Score:      f.Score,
		StartsAt:   f.StartsAt,
		FloorValue: f.FloorValue,
		Status:     f.Status,
	}
}

func (f *FunnelPreference) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelPreference starts a funnel preference in status idle.
func NewFunnelPreference(code string, label string) *FunnelPreference {
	return &FunnelPreference{
		Code:       code,
		Label:      label,
		Attempts:   0,
		Score:      0.0,
		StartsAt:   0,
		FloorValue: 0.0,
		Status:     FunnelPreferenceStatusIdle,
	}
}

// FunnelPreferenceRule is a rule a funnel preference must pass. Check returns its problems, or none.
type FunnelPreferenceRule interface {
	Check(item *FunnelPreference) []string
}

type FunnelPreferenceLabelLengthRule struct {
	MaxLength int
}

var _ FunnelPreferenceRule = (*FunnelPreferenceLabelLengthRule)(nil)

func (f *FunnelPreferenceLabelLengthRule) Check(item *FunnelPreference) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelPreferenceStartsAtRangeRule struct {
	Min int
	Max int
}

var _ FunnelPreferenceRule = (*FunnelPreferenceStartsAtRangeRule)(nil)

func (f *FunnelPreferenceStartsAtRangeRule) Check(item *FunnelPreference) []string {
	value := item.StartsAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelPreferenceAttemptsRangeRule struct {
	Min int
	Max int
}

var _ FunnelPreferenceRule = (*FunnelPreferenceAttemptsRangeRule)(nil)

func (f *FunnelPreferenceAttemptsRangeRule) Check(item *FunnelPreference) []string {
	value := item.Attempts
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ FunnelPreferenceRule = (*FunnelPreferenceCodeLengthRule)(nil)

func (f *FunnelPreferenceCodeLengthRule) Check(item *FunnelPreference) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelPreferenceRequiredLabelRule struct {
	Message string
}

var _ FunnelPreferenceRule = (*FunnelPreferenceRequiredLabelRule)(nil)

func (f *FunnelPreferenceRequiredLabelRule) Check(item *FunnelPreference) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelPreferenceRequiredCodeRule struct {
	Message string
}

var _ FunnelPreferenceRule = (*FunnelPreferenceRequiredCodeRule)(nil)

func (f *FunnelPreferenceRequiredCodeRule) Check(item *FunnelPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FunnelPreferenceValidator runs every rule of a funnel preference.
type FunnelPreferenceValidator struct {
	Rules []FunnelPreferenceRule
}

func (f *FunnelPreferenceValidator) Validate(item *FunnelPreference) []string {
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

func (f *FunnelPreferenceValidator) RequireValid(item *FunnelPreference) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelPreferenceValidator) ValidateAll(items []*FunnelPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelPreferenceValidator() *FunnelPreferenceValidator {
	return &FunnelPreferenceValidator{
		Rules: []FunnelPreferenceRule{
			&FunnelPreferenceLabelLengthRule{MaxLength: 80},
			&FunnelPreferenceStartsAtRangeRule{Min: 64, Max: 80},
			&FunnelPreferenceAttemptsRangeRule{Min: 80, Max: 3600},
			&FunnelPreferenceCodeLengthRule{MaxLength: 3600},
			&FunnelPreferenceRequiredLabelRule{Message: "funnel preference needs an entry"},
			&FunnelPreferenceRequiredCodeRule{Message: "funnel preference needs an entry"},
		},
	}
}

// FunnelPreferenceFactor is one step of the funnel preference calculation.
type FunnelPreferenceFactor interface {
	Describe() string
	Adjust(item *FunnelPreference, value float64) float64
}

type PercentFunnelPreferenceAdjuster struct {
	Percent float64
}

var _ FunnelPreferenceFactor = (*PercentFunnelPreferenceAdjuster)(nil)

func (p *PercentFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelPreferenceAdjuster) Adjust(item *FunnelPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFunnelPreferenceAdjuster struct {
	Minimum float64
}

var _ FunnelPreferenceFactor = (*MinimumFunnelPreferenceAdjuster)(nil)

func (m *MinimumFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFunnelPreferenceAdjuster) Adjust(item *FunnelPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelFunnelPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ FunnelPreferenceFactor = (*LabelFunnelPreferenceAdjuster)(nil)

func (l *LabelFunnelPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFunnelPreferenceAdjuster) Adjust(item *FunnelPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFunnelPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelPreferenceFactor = (*TieredFunnelPreferenceAdjuster)(nil)

func (tfpa *TieredFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpa.Bounds))
}

func (tfpa *TieredFunnelPreferenceAdjuster) Adjust(item *FunnelPreference, value float64) float64 {
	for index := range len(tfpa.Bounds) {
		if value <= tfpa.Bounds[index] && index < len(tfpa.Rates) {
			return value * tfpa.Rates[index]
		}
	}
	return value
}

type RoundingFunnelPreferenceAdjuster struct {
	Step float64
}

var _ FunnelPreferenceFactor = (*RoundingFunnelPreferenceAdjuster)(nil)

func (r *RoundingFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFunnelPreferenceAdjuster) Adjust(item *FunnelPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapFunnelPreferenceAdjuster struct {
	Cap float64
}

var _ FunnelPreferenceFactor = (*CapFunnelPreferenceAdjuster)(nil)

func (c *CapFunnelPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFunnelPreferenceAdjuster) Adjust(item *FunnelPreference, value float64) float64 {
	return min(value, c.Cap)
}

// FunnelPreferenceEngine runs the funnel preference steps in order and keeps a trace of each.
type FunnelPreferenceEngine struct {
	Steps   []FunnelPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelPreferenceEngine) Price(item *FunnelPreference) float64 {
	current := item.ProjectedLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelPreferenceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelPreferenceEngine) EvaluateAll(items []*FunnelPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFunnelPreferenceEngine() *FunnelPreferenceEngine {
	return &FunnelPreferenceEngine{
		Steps: []FunnelPreferenceFactor{
			&PercentFunnelPreferenceAdjuster{Percent: -17.2},
			&MinimumFunnelPreferenceAdjuster{Minimum: 34.3},
			&LabelFunnelPreferenceAdjuster{Factors: map[string]float64{"online": 0.76, "east": 1.34}},
			&TieredFunnelPreferenceAdjuster{
				Bounds: []float64{193.0, 4747.0, 6131.0, 8873.0},
				Rates:  []float64{1.04, 1.06, 1.2, 1.05},
			},
			&RoundingFunnelPreferenceAdjuster{Step: 0.1},
			&CapFunnelPreferenceAdjuster{Cap: 28790.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 73809.9,
	}
}

func FunnelPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyFunnelPreference names the band a funnel preference score falls in.
func ClassifyFunnelPreference(score float64) string {
	if score < 11.8 {
		return "critical"
	}
	if score < 21.7 {
		return "watch"
	}
	if score < 40.2 {
		return "low"
	}
	if score < 65.1 {
		return "minimal"
	}
	return "medium"
}

func FunnelPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeFunnelPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
