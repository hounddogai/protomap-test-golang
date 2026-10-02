// Package localizationplan holds the default localization plan records of assortment's localization work, and
// the rules, stores, and calculations around them.
package localizationplan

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

// DefaultLocalizationPlanStatus where a default localization plan is in its life cycle.
type DefaultLocalizationPlanStatus string

const (
	DefaultLocalizationPlanStatusNew     DefaultLocalizationPlanStatus = "new"
	DefaultLocalizationPlanStatusQueued  DefaultLocalizationPlanStatus = "queued"
	DefaultLocalizationPlanStatusRunning DefaultLocalizationPlanStatus = "running"
	DefaultLocalizationPlanStatusDone    DefaultLocalizationPlanStatus = "done"
	DefaultLocalizationPlanStatusFailed  DefaultLocalizationPlanStatus = "failed"
)

// DefaultLocalizationPlan is the record of a default localization plan and its current status.
type DefaultLocalizationPlan struct {
	Code      string
	Title     string
	ExpiresAt int
	UpdatedAt int
	Unit      string
	OwnerID   string
	Priority  int
	Reviewer  string
	Status    DefaultLocalizationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultLocalizationPlan) IsTerminal() bool {
	switch d.Status {
	case DefaultLocalizationPlanStatusFailed:
		return true
	}
	return false
}

func (d *DefaultLocalizationPlan) CanMoveTo(next DefaultLocalizationPlanStatus) bool {
	switch d.Status {
	case DefaultLocalizationPlanStatusNew:
		switch next {
		case DefaultLocalizationPlanStatusDone:
			return true
		}
		return false
	case DefaultLocalizationPlanStatusQueued:
		switch next {
		case DefaultLocalizationPlanStatusRunning:
			return true
		}
		return false
	case DefaultLocalizationPlanStatusRunning:
		return next == DefaultLocalizationPlanStatusFailed
	case DefaultLocalizationPlanStatusDone:
		switch next {
		case DefaultLocalizationPlanStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultLocalizationPlan) MoveTo(next DefaultLocalizationPlanStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default localization plan %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultLocalizationPlan) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultLocalizationPlan) WeightedLoad() float64 {
	return math.Round(float64(d.UpdatedAt)*float64(d.ExpiresAt)*100) / 100
}

func (d *DefaultLocalizationPlan) Copy() *DefaultLocalizationPlan {
	return &DefaultLocalizationPlan{
		Code:      d.Code,
		Title:     d.Title,
		ExpiresAt: d.ExpiresAt,
		UpdatedAt: d.UpdatedAt,
		Unit:      d.Unit,
		OwnerID:   d.OwnerID,
		Priority:  d.Priority,
		Reviewer:  d.Reviewer,
		Status:    d.Status,
	}
}

func (d *DefaultLocalizationPlan) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDefaultLocalizationPlan starts a default localization plan in status new.
func NewDefaultLocalizationPlan(code string, title string) *DefaultLocalizationPlan {
	return &DefaultLocalizationPlan{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		UpdatedAt: 0,
		Unit:      "",
		OwnerID:   "",
		Priority:  0,
		Reviewer:  "",
		Status:    DefaultLocalizationPlanStatusNew,
	}
}

// DefaultLocalizationPlanRule is a rule a default localization plan must pass. Check returns its problems, or
// none.
type DefaultLocalizationPlanRule interface {
	Check(item *DefaultLocalizationPlan) []string
}

type DefaultLocalizationPlanAllowedCodeRule struct {
	Allowed []string
}

var _ DefaultLocalizationPlanRule = (*DefaultLocalizationPlanAllowedCodeRule)(nil)

func (d *DefaultLocalizationPlanAllowedCodeRule) Check(item *DefaultLocalizationPlan) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type DefaultLocalizationPlanRequiredOwnerIDRule struct {
	Message string
}

var _ DefaultLocalizationPlanRule = (*DefaultLocalizationPlanRequiredOwnerIDRule)(nil)

func (d *DefaultLocalizationPlanRequiredOwnerIDRule) Check(item *DefaultLocalizationPlan) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultLocalizationPlanRequiredCodeRule struct {
	Message string
}

var _ DefaultLocalizationPlanRule = (*DefaultLocalizationPlanRequiredCodeRule)(nil)

func (d *DefaultLocalizationPlanRequiredCodeRule) Check(item *DefaultLocalizationPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultLocalizationPlanCodeLengthRule struct {
	MaxLength int
}

var _ DefaultLocalizationPlanRule = (*DefaultLocalizationPlanCodeLengthRule)(nil)

func (d *DefaultLocalizationPlanCodeLengthRule) Check(item *DefaultLocalizationPlan) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultLocalizationPlanPriorityRangeRule struct {
	Min int
	Max int
}

var _ DefaultLocalizationPlanRule = (*DefaultLocalizationPlanPriorityRangeRule)(nil)

func (d *DefaultLocalizationPlanPriorityRangeRule) Check(item *DefaultLocalizationPlan) []string {
	value := item.Priority
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultLocalizationPlanRequiredTitleRule struct {
	Message string
}

var _ DefaultLocalizationPlanRule = (*DefaultLocalizationPlanRequiredTitleRule)(nil)

func (d *DefaultLocalizationPlanRequiredTitleRule) Check(item *DefaultLocalizationPlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultLocalizationPlanValidator runs every rule of a default localization plan.
type DefaultLocalizationPlanValidator struct {
	Rules []DefaultLocalizationPlanRule
}

func (d *DefaultLocalizationPlanValidator) Validate(item *DefaultLocalizationPlan) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultLocalizationPlanValidator) RequireValid(item *DefaultLocalizationPlan) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultLocalizationPlanValidator) ValidateAll(items []*DefaultLocalizationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultLocalizationPlanValidator() *DefaultLocalizationPlanValidator {
	return &DefaultLocalizationPlanValidator{
		Rules: []DefaultLocalizationPlanRule{
			&DefaultLocalizationPlanAllowedCodeRule{Allowed: []string{"default", "default"}},
			&DefaultLocalizationPlanRequiredOwnerIDRule{Message: "default localization plan needs an entry"},
			&DefaultLocalizationPlanRequiredCodeRule{Message: "default localization plan needs an entry"},
			&DefaultLocalizationPlanCodeLengthRule{MaxLength: 255},
			&DefaultLocalizationPlanPriorityRangeRule{Min: 16, Max: 86400},
			&DefaultLocalizationPlanRequiredTitleRule{Message: "default localization plan needs a value"},
		},
	}
}

// DefaultLocalizationPlanModifier is one step of the default localization plan calculation.
type DefaultLocalizationPlanModifier interface {
	Describe() string
	Adjust(item *DefaultLocalizationPlan, value float64) float64
}

type PercentDefaultLocalizationPlanAdjuster struct {
	Percent float64
}

var _ DefaultLocalizationPlanModifier = (*PercentDefaultLocalizationPlanAdjuster)(nil)

func (p *PercentDefaultLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultLocalizationPlanAdjuster) Adjust(item *DefaultLocalizationPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type DefaultLocalizationPlanExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ DefaultLocalizationPlanModifier = (*DefaultLocalizationPlanExpiresAtOffsetAdjuster)(nil)

func (d *DefaultLocalizationPlanExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", d.Weight)
}

func (d *DefaultLocalizationPlanExpiresAtOffsetAdjuster) Adjust(item *DefaultLocalizationPlan, value float64) float64 {
	return value + float64(item.ExpiresAt)*d.Weight
}

type MinimumDefaultLocalizationPlanAdjuster struct {
	Minimum float64
}

var _ DefaultLocalizationPlanModifier = (*MinimumDefaultLocalizationPlanAdjuster)(nil)

func (m *MinimumDefaultLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultLocalizationPlanAdjuster) Adjust(item *DefaultLocalizationPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultLocalizationPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultLocalizationPlanModifier = (*TieredDefaultLocalizationPlanAdjuster)(nil)

func (tdlpa *TieredDefaultLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdlpa.Bounds))
}

func (tdlpa *TieredDefaultLocalizationPlanAdjuster) Adjust(item *DefaultLocalizationPlan, value float64) float64 {
	for index := range len(tdlpa.Bounds) {
		if value <= tdlpa.Bounds[index] && index < len(tdlpa.Rates) {
			return value * tdlpa.Rates[index]
		}
	}
	return value
}

type CapDefaultLocalizationPlanAdjuster struct {
	Cap float64
}

var _ DefaultLocalizationPlanModifier = (*CapDefaultLocalizationPlanAdjuster)(nil)

func (c *CapDefaultLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultLocalizationPlanAdjuster) Adjust(item *DefaultLocalizationPlan, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDefaultLocalizationPlanAdjuster struct {
	Step float64
}

var _ DefaultLocalizationPlanModifier = (*RoundingDefaultLocalizationPlanAdjuster)(nil)

func (r *RoundingDefaultLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultLocalizationPlanAdjuster) Adjust(item *DefaultLocalizationPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultLocalizationPlanEngine runs the default localization plan steps in order and keeps a trace of each.
type DefaultLocalizationPlanEngine struct {
	Steps   []DefaultLocalizationPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultLocalizationPlanEngine) Compute(item *DefaultLocalizationPlan) float64 {
	current := item.WeightedLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultLocalizationPlanEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultLocalizationPlanEngine) EvaluateAll(items []*DefaultLocalizationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultLocalizationPlanEngine() *DefaultLocalizationPlanEngine {
	return &DefaultLocalizationPlanEngine{
		Steps: []DefaultLocalizationPlanModifier{
			&PercentDefaultLocalizationPlanAdjuster{Percent: 7.3},
			&DefaultLocalizationPlanExpiresAtOffsetAdjuster{Weight: 1.14},
			&MinimumDefaultLocalizationPlanAdjuster{Minimum: 20.4},
			&TieredDefaultLocalizationPlanAdjuster{
				Bounds: []float64{872.0, 8086.0},
				Rates:  []float64{1.14, 1.14},
			},
			&CapDefaultLocalizationPlanAdjuster{Cap: 38889.0},
			&RoundingDefaultLocalizationPlanAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 51947.3,
	}
}

func DefaultLocalizationPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeDefaultLocalizationPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DefaultLocalizationPlanBudgetFit counts how many amounts fit in a budget of 71641.0, in order.
func DefaultLocalizationPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71641.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DefaultLocalizationPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
