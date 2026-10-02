package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveRangeReviewPolicyRule is a rule a adaptive range review policy must pass. Check returns its
// problems, or none.
type AdaptiveRangeReviewPolicyRule interface {
	Check(item *AdaptiveRangeReviewPolicy) []string
}

type AdaptiveRangeReviewPolicyCostRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveRangeReviewPolicyRule = (*AdaptiveRangeReviewPolicyCostRangeRule)(nil)

func (a *AdaptiveRangeReviewPolicyCostRangeRule) Check(item *AdaptiveRangeReviewPolicy) []string {
	value := item.Cost
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveRangeReviewPolicyRequiredTitleRule struct {
	Message string
}

var _ AdaptiveRangeReviewPolicyRule = (*AdaptiveRangeReviewPolicyRequiredTitleRule)(nil)

func (a *AdaptiveRangeReviewPolicyRequiredTitleRule) Check(item *AdaptiveRangeReviewPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveRangeReviewPolicyAllowedTitleRule struct {
	Allowed []string
}

var _ AdaptiveRangeReviewPolicyRule = (*AdaptiveRangeReviewPolicyAllowedTitleRule)(nil)

func (a *AdaptiveRangeReviewPolicyAllowedTitleRule) Check(item *AdaptiveRangeReviewPolicy) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

// AdaptiveRangeReviewPolicyValidator runs every rule of a adaptive range review policy.
type AdaptiveRangeReviewPolicyValidator struct {
	Rules []AdaptiveRangeReviewPolicyRule
}

func (a *AdaptiveRangeReviewPolicyValidator) Validate(item *AdaptiveRangeReviewPolicy) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveRangeReviewPolicyValidator) RequireValid(item *AdaptiveRangeReviewPolicy) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveRangeReviewPolicyValidator) ValidateAll(items []*AdaptiveRangeReviewPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveRangeReviewPolicyValidator() *AdaptiveRangeReviewPolicyValidator {
	return &AdaptiveRangeReviewPolicyValidator{
		Rules: []AdaptiveRangeReviewPolicyRule{
			&AdaptiveRangeReviewPolicyCostRangeRule{Min: 0.4, Max: 3435.6},
			&AdaptiveRangeReviewPolicyRequiredTitleRule{Message: "adaptive range review policy needs an entry"},
			&AdaptiveRangeReviewPolicyAllowedTitleRule{Allowed: []string{"regional", "primary", "seasonal"}},
		},
	}
}

// AdaptiveRangeReviewPolicyFactor is one step of the adaptive range review policy calculation.
type AdaptiveRangeReviewPolicyFactor interface {
	Describe() string
	Adjust(item *AdaptiveRangeReviewPolicy, value float64) float64
}

type RoundingAdaptiveRangeReviewPolicyAdjuster struct {
	Step float64
}

var _ AdaptiveRangeReviewPolicyFactor = (*RoundingAdaptiveRangeReviewPolicyAdjuster)(nil)

func (r *RoundingAdaptiveRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveRangeReviewPolicyAdjuster) Adjust(item *AdaptiveRangeReviewPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAdaptiveRangeReviewPolicyAdjuster struct {
	Minimum float64
}

var _ AdaptiveRangeReviewPolicyFactor = (*MinimumAdaptiveRangeReviewPolicyAdjuster)(nil)

func (m *MinimumAdaptiveRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveRangeReviewPolicyAdjuster) Adjust(item *AdaptiveRangeReviewPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAdaptiveRangeReviewPolicyAdjuster struct {
	Cap float64
}

var _ AdaptiveRangeReviewPolicyFactor = (*CapAdaptiveRangeReviewPolicyAdjuster)(nil)

func (c *CapAdaptiveRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveRangeReviewPolicyAdjuster) Adjust(item *AdaptiveRangeReviewPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAdaptiveRangeReviewPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptiveRangeReviewPolicyFactor = (*FlaggedAdaptiveRangeReviewPolicyAdjuster)(nil)

func (f *FlaggedAdaptiveRangeReviewPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptiveRangeReviewPolicyAdjuster) Adjust(item *AdaptiveRangeReviewPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptiveRangeReviewPolicyEngine runs the adaptive range review policy steps in order and keeps a trace of
// each.
type AdaptiveRangeReviewPolicyEngine struct {
	Steps   []AdaptiveRangeReviewPolicyFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveRangeReviewPolicyEngine) Compute(item *AdaptiveRangeReviewPolicy) float64 {
	current := item.EffectiveVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveRangeReviewPolicyEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveRangeReviewPolicyEngine) EvaluateAll(items []*AdaptiveRangeReviewPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAdaptiveRangeReviewPolicyEngine(flagsValue *flags.Registry) *AdaptiveRangeReviewPolicyEngine {
	return &AdaptiveRangeReviewPolicyEngine{
		Steps: []AdaptiveRangeReviewPolicyFactor{
			&RoundingAdaptiveRangeReviewPolicyAdjuster{Step: 5.0},
			&MinimumAdaptiveRangeReviewPolicyAdjuster{Minimum: 6.6},
			&CapAdaptiveRangeReviewPolicyAdjuster{Cap: 26320.0},
			&FlaggedAdaptiveRangeReviewPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-range-review-policy-strict",
				Percent: -6.8,
			},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 43545.7,
	}
}

func MergeAdaptiveRangeReviewPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAdaptiveRangeReviewPolicyCode puts a adaptive range review policy code in its canonical ARRP-
// form.
func NormalizeAdaptiveRangeReviewPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ARRP-") {
		return clean
	}
	return fmt.Sprintf("ARRP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAdaptiveRangeReviewPolicy runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveRangeReviewPolicy() int {
	policy := retry.DefaultPolicy("adaptive-range-review-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAdaptiveRangeReviewPolicy names the band a adaptive range review policy score falls in.
func ClassifyAdaptiveRangeReviewPolicy(score float64) string {
	if score < 79.8 {
		return "low"
	}
	if score < 92.1 {
		return "critical"
	}
	return "high"
}
