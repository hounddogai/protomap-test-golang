package reservation

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
)

// RebatePolicyRule is a rule a rebate policy must pass. Check returns its problems, or none.
type RebatePolicyRule interface {
	Check(item *RebatePolicy) []string
}

type RebatePolicyTitleLengthRule struct {
	MaxLength int
}

var _ RebatePolicyRule = (*RebatePolicyTitleLengthRule)(nil)

func (r *RebatePolicyTitleLengthRule) Check(item *RebatePolicy) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebatePolicyCodePrefixRule struct {
	Prefix string
}

var _ RebatePolicyRule = (*RebatePolicyCodePrefixRule)(nil)

func (r *RebatePolicyCodePrefixRule) Check(item *RebatePolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebatePolicyCodeLengthRule struct {
	MaxLength int
}

var _ RebatePolicyRule = (*RebatePolicyCodeLengthRule)(nil)

func (r *RebatePolicyCodeLengthRule) Check(item *RebatePolicy) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebatePolicyRequiredLocaleRule struct {
	Message string
}

var _ RebatePolicyRule = (*RebatePolicyRequiredLocaleRule)(nil)

func (r *RebatePolicyRequiredLocaleRule) Check(item *RebatePolicy) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebatePolicyRequiredCodeRule struct {
	Message string
}

var _ RebatePolicyRule = (*RebatePolicyRequiredCodeRule)(nil)

func (r *RebatePolicyRequiredCodeRule) Check(item *RebatePolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RebatePolicyValidator runs every rule of a rebate policy.
type RebatePolicyValidator struct {
	Rules []RebatePolicyRule
}

func (r *RebatePolicyValidator) Validate(item *RebatePolicy) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebatePolicyValidator) RequireValid(item *RebatePolicy) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebatePolicyValidator) ValidateAll(items []*RebatePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebatePolicyValidator() *RebatePolicyValidator {
	return &RebatePolicyValidator{
		Rules: []RebatePolicyRule{
			&RebatePolicyTitleLengthRule{MaxLength: 16},
			&RebatePolicyCodePrefixRule{Prefix: "OPS"},
			&RebatePolicyCodeLengthRule{MaxLength: 1000},
			&RebatePolicyRequiredLocaleRule{Message: "rebate policy needs an entry"},
			&RebatePolicyRequiredCodeRule{Message: "rebate policy needs an entry"},
		},
	}
}

// RebatePolicyStep is one step of the rebate policy calculation.
type RebatePolicyStep interface {
	Describe() string
	Adjust(item *RebatePolicy, value float64) float64
}

type CapRebatePolicyAdjuster struct {
	Cap float64
}

var _ RebatePolicyStep = (*CapRebatePolicyAdjuster)(nil)

func (c *CapRebatePolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebatePolicyAdjuster) Adjust(item *RebatePolicy, value float64) float64 {
	return min(value, c.Cap)
}

type RebatePolicyDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ RebatePolicyStep = (*RebatePolicyDiscountRateOffsetAdjuster)(nil)

func (r *RebatePolicyDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", r.Weight)
}

func (r *RebatePolicyDiscountRateOffsetAdjuster) Adjust(item *RebatePolicy, value float64) float64 {
	return value + item.DiscountRate*r.Weight
}

type LocaleRebatePolicyAdjuster struct {
	Factors map[string]float64
}

var _ RebatePolicyStep = (*LocaleRebatePolicyAdjuster)(nil)

func (l *LocaleRebatePolicyAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleRebatePolicyAdjuster) Adjust(item *RebatePolicy, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RebatePolicyEngine runs the rebate policy steps in order and keeps a trace of each.
type RebatePolicyEngine struct {
	Steps   []RebatePolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebatePolicyEngine) Price(item *RebatePolicy) float64 {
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

func (r *RebatePolicyEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebatePolicyEngine) EvaluateAll(items []*RebatePolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebatePolicyEngine() *RebatePolicyEngine {
	return &RebatePolicyEngine{
		Steps: []RebatePolicyStep{
			&CapRebatePolicyAdjuster{Cap: 32591.0},
			&RebatePolicyDiscountRateOffsetAdjuster{Weight: 1.45},
			&LocaleRebatePolicyAdjuster{Factors: map[string]float64{"south": 0.88}},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 20794.6,
	}
}

func RebatePolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeRebatePolicy runs the default retry policy against a probe that succeeds late.
func ProbeRebatePolicy() int {
	policy := retry.DefaultPolicy("rebate-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRebatePolicy names the band a rebate policy score falls in.
func ClassifyRebatePolicy(score float64) string {
	if score < 21.7 {
		return "watch"
	}
	if score < 60.9 {
		return "high"
	}
	if score < 72.0 {
		return "low"
	}
	return "elevated"
}
