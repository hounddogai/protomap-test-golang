package summary

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveCommissionScoreStatus where a adaptive commission score is in its life cycle.
type AdaptiveCommissionScoreStatus string

const (
	AdaptiveCommissionScoreStatusIdle     AdaptiveCommissionScoreStatus = "idle"
	AdaptiveCommissionScoreStatusWarming  AdaptiveCommissionScoreStatus = "warming"
	AdaptiveCommissionScoreStatusReady    AdaptiveCommissionScoreStatus = "ready"
	AdaptiveCommissionScoreStatusDraining AdaptiveCommissionScoreStatus = "draining"
	AdaptiveCommissionScoreStatusStopped  AdaptiveCommissionScoreStatus = "stopped"
)

// AdaptiveCommissionScore is a adaptive commission score as the commission team keeps it.
type AdaptiveCommissionScore struct {
	Code     string
	Name     string
	Segment  string
	Visible  bool
	Margin   float64
	Checksum string
	Status   AdaptiveCommissionScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveCommissionScore) IsTerminal() bool {
	switch a.Status {
	case AdaptiveCommissionScoreStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveCommissionScore) CanMoveTo(next AdaptiveCommissionScoreStatus) bool {
	switch a.Status {
	case AdaptiveCommissionScoreStatusIdle:
		switch next {
		case AdaptiveCommissionScoreStatusReady:
			return true
		}
		return false
	case AdaptiveCommissionScoreStatusWarming:
		return next == AdaptiveCommissionScoreStatusStopped
	case AdaptiveCommissionScoreStatusReady:
		return next == AdaptiveCommissionScoreStatusDraining
	case AdaptiveCommissionScoreStatusDraining:
		switch next {
		case AdaptiveCommissionScoreStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveCommissionScore) MoveTo(next AdaptiveCommissionScoreStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive commission score %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveCommissionScore) Label() string {
	return fmt.Sprintf("%v %v", "adaptive commission score", a.Code)
}

func (a *AdaptiveCommissionScore) MeasuredValue() float64 {
	return a.Margin
}

func (a *AdaptiveCommissionScore) Copy() *AdaptiveCommissionScore {
	return &AdaptiveCommissionScore{
		Code:     a.Code,
		Name:     a.Name,
		Segment:  a.Segment,
		Visible:  a.Visible,
		Margin:   a.Margin,
		Checksum: a.Checksum,
		Status:   a.Status,
	}
}

func (a *AdaptiveCommissionScore) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAdaptiveCommissionScore starts a adaptive commission score in status idle.
func NewAdaptiveCommissionScore(code string, name string) *AdaptiveCommissionScore {
	return &AdaptiveCommissionScore{
		Code:     code,
		Name:     name,
		Segment:  "",
		Visible:  false,
		Margin:   0.0,
		Checksum: "",
		Status:   AdaptiveCommissionScoreStatusIdle,
	}
}

// AdaptiveCommissionScoreRule is a rule a adaptive commission score must pass. Check returns its problems, or
// none.
type AdaptiveCommissionScoreRule interface {
	Check(item *AdaptiveCommissionScore) []string
}

type AdaptiveCommissionScoreChecksumLengthRule struct {
	MaxLength int
}

var _ AdaptiveCommissionScoreRule = (*AdaptiveCommissionScoreChecksumLengthRule)(nil)

func (a *AdaptiveCommissionScoreChecksumLengthRule) Check(item *AdaptiveCommissionScore) []string {
	size := len(item.Checksum)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveCommissionScoreSegmentLengthRule struct {
	MaxLength int
}

var _ AdaptiveCommissionScoreRule = (*AdaptiveCommissionScoreSegmentLengthRule)(nil)

func (a *AdaptiveCommissionScoreSegmentLengthRule) Check(item *AdaptiveCommissionScore) []string {
	size := len(item.Segment)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveCommissionScoreCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveCommissionScoreRule = (*AdaptiveCommissionScoreCodePrefixRule)(nil)

func (a *AdaptiveCommissionScoreCodePrefixRule) Check(item *AdaptiveCommissionScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveCommissionScoreMarginRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveCommissionScoreRule = (*AdaptiveCommissionScoreMarginRangeRule)(nil)

func (a *AdaptiveCommissionScoreMarginRangeRule) Check(item *AdaptiveCommissionScore) []string {
	value := item.Margin
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveCommissionScoreValidator runs every rule of a adaptive commission score.
type AdaptiveCommissionScoreValidator struct {
	Rules []AdaptiveCommissionScoreRule
}

func (a *AdaptiveCommissionScoreValidator) Validate(item *AdaptiveCommissionScore) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveCommissionScoreValidator) RequireValid(item *AdaptiveCommissionScore) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveCommissionScoreValidator) ValidateAll(items []*AdaptiveCommissionScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveCommissionScoreValidator() *AdaptiveCommissionScoreValidator {
	return &AdaptiveCommissionScoreValidator{
		Rules: []AdaptiveCommissionScoreRule{
			&AdaptiveCommissionScoreChecksumLengthRule{MaxLength: 64},
			&AdaptiveCommissionScoreSegmentLengthRule{MaxLength: 3600},
			&AdaptiveCommissionScoreCodePrefixRule{Prefix: "Q"},
			&AdaptiveCommissionScoreMarginRangeRule{Min: 9.7, Max: 1343.8},
		},
	}
}

// AdaptiveCommissionScoreAdjuster is one step of the adaptive commission score calculation.
type AdaptiveCommissionScoreAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveCommissionScore, value float64) float64
}

type AdaptiveCommissionScoreMarginOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveCommissionScoreAdjuster = (*AdaptiveCommissionScoreMarginOffsetAdjuster)(nil)

func (a *AdaptiveCommissionScoreMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", a.Weight)
}

func (a *AdaptiveCommissionScoreMarginOffsetAdjuster) Adjust(item *AdaptiveCommissionScore, value float64) float64 {
	return value + item.Margin*a.Weight
}

type PercentAdaptiveCommissionScoreAdjuster struct {
	Percent float64
}

var _ AdaptiveCommissionScoreAdjuster = (*PercentAdaptiveCommissionScoreAdjuster)(nil)

func (p *PercentAdaptiveCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveCommissionScoreAdjuster) Adjust(item *AdaptiveCommissionScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentAdaptiveCommissionScoreAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveCommissionScoreAdjuster = (*SegmentAdaptiveCommissionScoreAdjuster)(nil)

func (s *SegmentAdaptiveCommissionScoreAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentAdaptiveCommissionScoreAdjuster) Adjust(item *AdaptiveCommissionScore, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredAdaptiveCommissionScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveCommissionScoreAdjuster = (*TieredAdaptiveCommissionScoreAdjuster)(nil)

func (tacsa *TieredAdaptiveCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tacsa.Bounds))
}

func (tacsa *TieredAdaptiveCommissionScoreAdjuster) Adjust(item *AdaptiveCommissionScore, value float64) float64 {
	for index := range len(tacsa.Bounds) {
		if value <= tacsa.Bounds[index] && index < len(tacsa.Rates) {
			return value * tacsa.Rates[index]
		}
	}
	return value
}

type RoundingAdaptiveCommissionScoreAdjuster struct {
	Step float64
}

var _ AdaptiveCommissionScoreAdjuster = (*RoundingAdaptiveCommissionScoreAdjuster)(nil)

func (r *RoundingAdaptiveCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveCommissionScoreAdjuster) Adjust(item *AdaptiveCommissionScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAdaptiveCommissionScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveCommissionScoreAdjuster = (*FlaggedAdaptiveCommissionScoreAdjuster)(nil)

func (f *FlaggedAdaptiveCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveCommissionScoreAdjuster) Adjust(item *AdaptiveCommissionScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptiveCommissionScoreEngine runs the adaptive commission score steps in order and keeps a trace of each.
type AdaptiveCommissionScoreEngine struct {
	Steps   []AdaptiveCommissionScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveCommissionScoreEngine) Price(item *AdaptiveCommissionScore) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveCommissionScoreEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveCommissionScoreEngine) EvaluateAll(items []*AdaptiveCommissionScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveCommissionScoreEngine(flagsValue *flags.Registry) *AdaptiveCommissionScoreEngine {
	return &AdaptiveCommissionScoreEngine{
		Steps: []AdaptiveCommissionScoreAdjuster{
			&AdaptiveCommissionScoreMarginOffsetAdjuster{Weight: 1.71},
			&PercentAdaptiveCommissionScoreAdjuster{Percent: 3.7},
			&SegmentAdaptiveCommissionScoreAdjuster{Factors: map[string]float64{"north": 1.06}},
			&TieredAdaptiveCommissionScoreAdjuster{
				Bounds: []float64{1975.0, 2346.0, 8887.0},
				Rates:  []float64{1.13, 0.85, 0.93},
			},
			&RoundingAdaptiveCommissionScoreAdjuster{Step: 0.25},
			&FlaggedAdaptiveCommissionScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-commission-score-capped",
				Percent: -0.8,
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 10338.7,
	}
}

// ClassifyAdaptiveCommissionScore names the band a adaptive commission score score falls in.
func ClassifyAdaptiveCommissionScore(score float64) string {
	if score < 34.5 {
		return "low"
	}
	if score < 48.3 {
		return "critical"
	}
	return "high"
}

// ProbeAdaptiveCommissionScore runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveCommissionScore() int {
	policy := retry.DefaultPolicy("adaptive-commission-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
