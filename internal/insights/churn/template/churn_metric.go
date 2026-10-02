package template

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnMetricStatus where a churn metric is in its life cycle.
type ChurnMetricStatus string

const (
	ChurnMetricStatusOpen     ChurnMetricStatus = "open"
	ChurnMetricStatusInReview ChurnMetricStatus = "in_review"
	ChurnMetricStatusResolved ChurnMetricStatus = "resolved"
	ChurnMetricStatusReopened ChurnMetricStatus = "reopened"
	ChurnMetricStatusArchived ChurnMetricStatus = "archived"
)

// ChurnMetric is one churn metric, with what the planners need to act on it.
type ChurnMetric struct {
	Code     string
	Title    string
	Brand    string
	Timezone string
	Ceiling  float64
	Status   ChurnMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnMetric) IsTerminal() bool {
	switch c.Status {
	case ChurnMetricStatusArchived:
		return true
	}
	return false
}

func (c *ChurnMetric) CanMoveTo(next ChurnMetricStatus) bool {
	switch c.Status {
	case ChurnMetricStatusOpen:
		switch next {
		case ChurnMetricStatusReopened:
			return true
		}
		return false
	case ChurnMetricStatusInReview:
		switch next {
		case ChurnMetricStatusReopened, ChurnMetricStatusArchived:
			return true
		}
		return false
	case ChurnMetricStatusResolved:
		switch next {
		case ChurnMetricStatusReopened:
			return true
		}
		return false
	case ChurnMetricStatusReopened:
		switch next {
		case ChurnMetricStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnMetric) MoveTo(next ChurnMetricStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn metric %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnMetric) Label() string {
	return fmt.Sprintf("%v %v", "churn metric", c.Code)
}

func (c *ChurnMetric) MeasuredValue() float64 {
	return c.Ceiling
}

func (c *ChurnMetric) Copy() *ChurnMetric {
	return &ChurnMetric{
		Code:     c.Code,
		Title:    c.Title,
		Brand:    c.Brand,
		Timezone: c.Timezone,
		Ceiling:  c.Ceiling,
		Status:   c.Status,
	}
}

func (c *ChurnMetric) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnMetric starts a churn metric in status open.
func NewChurnMetric(code string, title string) *ChurnMetric {
	return &ChurnMetric{
		Code:     code,
		Title:    title,
		Brand:    "",
		Timezone: "",
		Ceiling:  0.0,
		Status:   ChurnMetricStatusOpen,
	}
}

// ChurnMetricRule is a rule a churn metric must pass. Check returns its problems, or none.
type ChurnMetricRule interface {
	Check(item *ChurnMetric) []string
}

type ChurnMetricRequiredTimezoneRule struct {
	Message string
}

var _ ChurnMetricRule = (*ChurnMetricRequiredTimezoneRule)(nil)

func (c *ChurnMetricRequiredTimezoneRule) Check(item *ChurnMetric) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnMetricBrandLengthRule struct {
	MaxLength int
}

var _ ChurnMetricRule = (*ChurnMetricBrandLengthRule)(nil)

func (c *ChurnMetricBrandLengthRule) Check(item *ChurnMetric) []string {
	size := len(item.Brand)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnMetricRequiredCodeRule struct {
	Message string
}

var _ ChurnMetricRule = (*ChurnMetricRequiredCodeRule)(nil)

func (c *ChurnMetricRequiredCodeRule) Check(item *ChurnMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnMetricRequiredBrandRule struct {
	Message string
}

var _ ChurnMetricRule = (*ChurnMetricRequiredBrandRule)(nil)

func (c *ChurnMetricRequiredBrandRule) Check(item *ChurnMetric) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnMetricValidator runs every rule of a churn metric.
type ChurnMetricValidator struct {
	Rules []ChurnMetricRule
}

func (c *ChurnMetricValidator) Validate(item *ChurnMetric) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ChurnMetricValidator) RequireValid(item *ChurnMetric) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnMetricValidator) ValidateAll(items []*ChurnMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnMetricValidator() *ChurnMetricValidator {
	return &ChurnMetricValidator{
		Rules: []ChurnMetricRule{
			&ChurnMetricRequiredTimezoneRule{Message: "churn metric needs an entry"},
			&ChurnMetricBrandLengthRule{MaxLength: 16},
			&ChurnMetricRequiredCodeRule{Message: "churn metric needs this field"},
			&ChurnMetricRequiredBrandRule{Message: "churn metric needs this field"},
		},
	}
}

// ChurnMetricStep is one step of the churn metric calculation.
type ChurnMetricStep interface {
	Describe() string
	Adjust(item *ChurnMetric, value float64) float64
}

type FlaggedChurnMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnMetricStep = (*FlaggedChurnMetricAdjuster)(nil)

func (f *FlaggedChurnMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnMetricAdjuster) Adjust(item *ChurnMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredChurnMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnMetricStep = (*TieredChurnMetricAdjuster)(nil)

func (tcma *TieredChurnMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredChurnMetricAdjuster) Adjust(item *ChurnMetric, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type TitleChurnMetricAdjuster struct {
	Factors map[string]float64
}

var _ ChurnMetricStep = (*TitleChurnMetricAdjuster)(nil)

func (tcma *TitleChurnMetricAdjuster) Describe() string {
	return "by title"
}

func (tcma *TitleChurnMetricAdjuster) Adjust(item *ChurnMetric, value float64) float64 {
	factor, ok := tcma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChurnMetricEngine runs the churn metric steps in order and keeps a trace of each.
type ChurnMetricEngine struct {
	Steps   []ChurnMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnMetricEngine) Price(item *ChurnMetric) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnMetricEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnMetricEngine) EvaluateAll(items []*ChurnMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChurnMetricEngine(flagsValue *flags.Registry) *ChurnMetricEngine {
	return &ChurnMetricEngine{
		Steps: []ChurnMetricStep{
			&FlaggedChurnMetricAdjuster{Flags: flagsValue, Flag: "churn-metric-legacy", Percent: -0.8},
			&TieredChurnMetricAdjuster{Bounds: []float64{1302.0, 5644.0}, Rates: []float64{1.2, 1.19}},
			&TitleChurnMetricAdjuster{Factors: map[string]float64{"north": 0.95, "east": 1.15}},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 43593.7,
	}
}

// ChurnMetricBudgetFit counts how many amounts fit in a budget of 51663.0, in order.
func ChurnMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51663.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChurnMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
