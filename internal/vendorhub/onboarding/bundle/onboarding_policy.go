package bundle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingPolicyRule is a rule a onboarding policy must pass. Check returns its problems, or none.
type OnboardingPolicyRule interface {
	Check(item *OnboardingPolicy) []string
}

type OnboardingPolicyRequiredSegmentRule struct {
	Message string
}

var _ OnboardingPolicyRule = (*OnboardingPolicyRequiredSegmentRule)(nil)

func (o *OnboardingPolicyRequiredSegmentRule) Check(item *OnboardingPolicy) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingPolicyCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingPolicyRule = (*OnboardingPolicyCodeLengthRule)(nil)

func (o *OnboardingPolicyCodeLengthRule) Check(item *OnboardingPolicy) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingPolicyAllowedTaxCodeRule struct {
	Allowed []string
}

var _ OnboardingPolicyRule = (*OnboardingPolicyAllowedTaxCodeRule)(nil)

func (o *OnboardingPolicyAllowedTaxCodeRule) Check(item *OnboardingPolicy) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is above maximum", item.TaxCode)}
	}
	return []string{}
}

type OnboardingPolicyRequiredNameRule struct {
	Message string
}

var _ OnboardingPolicyRule = (*OnboardingPolicyRequiredNameRule)(nil)

func (o *OnboardingPolicyRequiredNameRule) Check(item *OnboardingPolicy) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingPolicyPackSizeRangeRule struct {
	Min int
	Max int
}

var _ OnboardingPolicyRule = (*OnboardingPolicyPackSizeRangeRule)(nil)

func (o *OnboardingPolicyPackSizeRangeRule) Check(item *OnboardingPolicy) []string {
	value := item.PackSize
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, o.Max))
	}
	return problems
}

// OnboardingPolicyValidator runs every rule of a onboarding policy.
type OnboardingPolicyValidator struct {
	Rules []OnboardingPolicyRule
}

func (o *OnboardingPolicyValidator) Validate(item *OnboardingPolicy) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingPolicyValidator) RequireValid(item *OnboardingPolicy) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingPolicyValidator) ValidateAll(items []*OnboardingPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingPolicyValidator() *OnboardingPolicyValidator {
	return &OnboardingPolicyValidator{
		Rules: []OnboardingPolicyRule{
			&OnboardingPolicyRequiredSegmentRule{Message: "onboarding policy needs an entry"},
			&OnboardingPolicyCodeLengthRule{MaxLength: 1000},
			&OnboardingPolicyAllowedTaxCodeRule{Allowed: []string{"legacy", "regional"}},
			&OnboardingPolicyRequiredNameRule{Message: "onboarding policy needs an entry"},
			&OnboardingPolicyPackSizeRangeRule{Min: 255, Max: 86400},
		},
	}
}

// OnboardingPolicyModifier is one step of the onboarding policy calculation.
type OnboardingPolicyModifier interface {
	Describe() string
	Adjust(item *OnboardingPolicy, value float64) float64
}

type CapOnboardingPolicyAdjuster struct {
	Cap float64
}

var _ OnboardingPolicyModifier = (*CapOnboardingPolicyAdjuster)(nil)

func (c *CapOnboardingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingPolicyAdjuster) Adjust(item *OnboardingPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingOnboardingPolicyAdjuster struct {
	Step float64
}

var _ OnboardingPolicyModifier = (*RoundingOnboardingPolicyAdjuster)(nil)

func (r *RoundingOnboardingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingPolicyAdjuster) Adjust(item *OnboardingPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumOnboardingPolicyAdjuster struct {
	Minimum float64
}

var _ OnboardingPolicyModifier = (*MinimumOnboardingPolicyAdjuster)(nil)

func (m *MinimumOnboardingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingPolicyAdjuster) Adjust(item *OnboardingPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OnboardingPolicyRatioOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingPolicyModifier = (*OnboardingPolicyRatioOffsetAdjuster)(nil)

func (o *OnboardingPolicyRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", o.Weight)
}

func (o *OnboardingPolicyRatioOffsetAdjuster) Adjust(item *OnboardingPolicy, value float64) float64 {
	return value + item.Ratio*o.Weight
}

type RegionOnboardingPolicyAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingPolicyModifier = (*RegionOnboardingPolicyAdjuster)(nil)

func (r *RegionOnboardingPolicyAdjuster) Describe() string {
	return "by region"
}

func (r *RegionOnboardingPolicyAdjuster) Adjust(item *OnboardingPolicy, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OnboardingPolicyEngine runs the onboarding policy steps in order and keeps a trace of each.
type OnboardingPolicyEngine struct {
	Steps   []OnboardingPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingPolicyEngine) Run(item *OnboardingPolicy) float64 {
	current := item.AdjustedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingPolicyEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingPolicyEngine) EvaluateAll(items []*OnboardingPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOnboardingPolicyEngine() *OnboardingPolicyEngine {
	return &OnboardingPolicyEngine{
		Steps: []OnboardingPolicyModifier{
			&CapOnboardingPolicyAdjuster{Cap: 3851.0},
			&RoundingOnboardingPolicyAdjuster{Step: 0.05},
			&MinimumOnboardingPolicyAdjuster{Minimum: 44.6},
			&OnboardingPolicyRatioOffsetAdjuster{Weight: 1.16},
			&RegionOnboardingPolicyAdjuster{Factors: map[string]float64{"central": 1.25}},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 12634.6,
	}
}

// OnboardingPolicyView how screens and exports show a onboarding policy.
type OnboardingPolicyView struct {
	CodeText    string
	Name        string
	Ratio       string
	PackSize    string
	Region      string
	Segment     string
	TaxCodeText string
	StatusLabel string
}

func ToOnboardingPolicyView(item *OnboardingPolicy) *OnboardingPolicyView {
	return &OnboardingPolicyView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        text.Truncate(item.Name, 120),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		Region:      item.Region,
		Segment:     item.Segment,
		TaxCodeText: item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingPolicyViews(items []*OnboardingPolicy) []*OnboardingPolicyView {
	views := []*OnboardingPolicyView{}
	for _, item := range items {
		views = append(views, ToOnboardingPolicyView(item))
	}
	return views
}

func SumOnboardingPolicyView(view *OnboardingPolicyView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedRatio + float64(parsedPackSize), nil
}

func OnboardingPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OnboardingPolicyBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// OnboardingPolicyBudgetFit counts how many amounts fit in a budget of 44398.0, in order.
func OnboardingPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44398.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOnboardingPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
