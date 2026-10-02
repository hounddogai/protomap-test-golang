// Package rule holds the default forecast run rule records of replenishment's forecast run work, and the
// rules, stores, and calculations around them.
package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultForecastRunRuleStatus where a default forecast run rule is in its life cycle.
type DefaultForecastRunRuleStatus string

const (
	DefaultForecastRunRuleStatusNew     DefaultForecastRunRuleStatus = "new"
	DefaultForecastRunRuleStatusQueued  DefaultForecastRunRuleStatus = "queued"
	DefaultForecastRunRuleStatusRunning DefaultForecastRunRuleStatus = "running"
	DefaultForecastRunRuleStatusDone    DefaultForecastRunRuleStatus = "done"
	DefaultForecastRunRuleStatusFailed  DefaultForecastRunRuleStatus = "failed"
)

// DefaultForecastRunRule is a default forecast run rule. Its code is unique within a tenant.
type DefaultForecastRunRule struct {
	Code         string
	Label        string
	ContactEmail string
	Unit         string
	Attributes   map[string]string
	Score        float64
	Status       DefaultForecastRunRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultForecastRunRule) IsTerminal() bool {
	switch d.Status {
	case DefaultForecastRunRuleStatusFailed:
		return true
	}
	return false
}

func (d *DefaultForecastRunRule) CanMoveTo(next DefaultForecastRunRuleStatus) bool {
	switch d.Status {
	case DefaultForecastRunRuleStatusNew:
		return next == DefaultForecastRunRuleStatusQueued || next == DefaultForecastRunRuleStatusFailed
	case DefaultForecastRunRuleStatusQueued:
		return next == DefaultForecastRunRuleStatusFailed
	case DefaultForecastRunRuleStatusRunning:
		return next == DefaultForecastRunRuleStatusDone || next == DefaultForecastRunRuleStatusFailed
	case DefaultForecastRunRuleStatusDone:
		switch next {
		case DefaultForecastRunRuleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultForecastRunRule) MoveTo(next DefaultForecastRunRuleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default forecast run rule %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultForecastRunRule) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default forecast run rule", d.Code)
}

func (d *DefaultForecastRunRule) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DefaultForecastRunRule) MeasuredValue() float64 {
	return d.Score
}

func (d *DefaultForecastRunRule) Copy() *DefaultForecastRunRule {
	return &DefaultForecastRunRule{
		Code:         d.Code,
		Label:        d.Label,
		ContactEmail: d.ContactEmail,
		Unit:         d.Unit,
		Attributes:   d.Attributes,
		Score:        d.Score,
		Status:       d.Status,
	}
}

func (d *DefaultForecastRunRule) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDefaultForecastRunRule starts a default forecast run rule in status new.
func NewDefaultForecastRunRule(code string, label string) *DefaultForecastRunRule {
	return &DefaultForecastRunRule{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Unit:         "",
		Attributes:   map[string]string{},
		Score:        0.0,
		Status:       DefaultForecastRunRuleStatusNew,
	}
}

// DefaultForecastRunRuleRule is a rule a default forecast run rule must pass. Check returns its problems, or
// none.
type DefaultForecastRunRuleRule interface {
	Check(item *DefaultForecastRunRule) []string
}

type DefaultForecastRunRuleCodeLengthRule struct {
	MaxLength int
}

var _ DefaultForecastRunRuleRule = (*DefaultForecastRunRuleCodeLengthRule)(nil)

func (d *DefaultForecastRunRuleCodeLengthRule) Check(item *DefaultForecastRunRule) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultForecastRunRuleRequiredLabelRule struct {
	Message string
}

var _ DefaultForecastRunRuleRule = (*DefaultForecastRunRuleRequiredLabelRule)(nil)

func (d *DefaultForecastRunRuleRequiredLabelRule) Check(item *DefaultForecastRunRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultForecastRunRuleLabelLengthRule struct {
	MaxLength int
}

var _ DefaultForecastRunRuleRule = (*DefaultForecastRunRuleLabelLengthRule)(nil)

func (d *DefaultForecastRunRuleLabelLengthRule) Check(item *DefaultForecastRunRule) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultForecastRunRuleValidator runs every rule of a default forecast run rule.
type DefaultForecastRunRuleValidator struct {
	Rules []DefaultForecastRunRuleRule
}

func (d *DefaultForecastRunRuleValidator) Validate(item *DefaultForecastRunRule) []string {
	problems := []string{}
	for _, ruleValue := range d.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DefaultForecastRunRuleValidator) RequireValid(item *DefaultForecastRunRule) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultForecastRunRuleValidator) ValidateAll(items []*DefaultForecastRunRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultForecastRunRuleValidator() *DefaultForecastRunRuleValidator {
	return &DefaultForecastRunRuleValidator{
		Rules: []DefaultForecastRunRuleRule{
			&DefaultForecastRunRuleCodeLengthRule{MaxLength: 16},
			&DefaultForecastRunRuleRequiredLabelRule{Message: "default forecast run rule needs a value"},
			&DefaultForecastRunRuleLabelLengthRule{MaxLength: 64},
		},
	}
}

// DefaultForecastRunRuleStep is one step of the default forecast run rule calculation.
type DefaultForecastRunRuleStep interface {
	Describe() string
	Adjust(item *DefaultForecastRunRule, value float64) float64
}

type DefaultForecastRunRuleScoreOffsetAdjuster struct {
	Weight float64
}

var _ DefaultForecastRunRuleStep = (*DefaultForecastRunRuleScoreOffsetAdjuster)(nil)

func (d *DefaultForecastRunRuleScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", d.Weight)
}

func (d *DefaultForecastRunRuleScoreOffsetAdjuster) Adjust(item *DefaultForecastRunRule, value float64) float64 {
	return value + item.Score*d.Weight
}

type MinimumDefaultForecastRunRuleAdjuster struct {
	Minimum float64
}

var _ DefaultForecastRunRuleStep = (*MinimumDefaultForecastRunRuleAdjuster)(nil)

func (m *MinimumDefaultForecastRunRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultForecastRunRuleAdjuster) Adjust(item *DefaultForecastRunRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultForecastRunRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultForecastRunRuleStep = (*TieredDefaultForecastRunRuleAdjuster)(nil)

func (tdfrra *TieredDefaultForecastRunRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdfrra.Bounds))
}

func (tdfrra *TieredDefaultForecastRunRuleAdjuster) Adjust(item *DefaultForecastRunRule, value float64) float64 {
	for index := range len(tdfrra.Bounds) {
		if value <= tdfrra.Bounds[index] && index < len(tdfrra.Rates) {
			return value * tdfrra.Rates[index]
		}
	}
	return value
}

// DefaultForecastRunRuleEngine runs the default forecast run rule steps in order and keeps a trace of each.
type DefaultForecastRunRuleEngine struct {
	Steps   []DefaultForecastRunRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultForecastRunRuleEngine) Price(item *DefaultForecastRunRule) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultForecastRunRuleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultForecastRunRuleEngine) EvaluateAll(items []*DefaultForecastRunRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultForecastRunRuleEngine() *DefaultForecastRunRuleEngine {
	return &DefaultForecastRunRuleEngine{
		Steps: []DefaultForecastRunRuleStep{
			&DefaultForecastRunRuleScoreOffsetAdjuster{Weight: 1.16},
			&MinimumDefaultForecastRunRuleAdjuster{Minimum: 45.7},
			&TieredDefaultForecastRunRuleAdjuster{
				Bounds: []float64{1138.0, 2672.0, 2750.0},
				Rates:  []float64{0.9, 1.07, 1.04},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 87997.3,
	}
}

func MergeDefaultForecastRunRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDefaultForecastRunRule runs the default retry policy against a probe that succeeds late.
func ProbeDefaultForecastRunRule() int {
	policy := retry.DefaultPolicy("default-forecast-run-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DefaultForecastRunRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DefaultForecastRunRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
