package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionPlanStatus where a attribution plan is in its life cycle.
type AttributionPlanStatus string

const (
	AttributionPlanStatusIdle     AttributionPlanStatus = "idle"
	AttributionPlanStatusWarming  AttributionPlanStatus = "warming"
	AttributionPlanStatusReady    AttributionPlanStatus = "ready"
	AttributionPlanStatusDraining AttributionPlanStatus = "draining"
	AttributionPlanStatusStopped  AttributionPlanStatus = "stopped"
)

// AttributionPlan is the record of a attribution plan and its current status.
type AttributionPlan struct {
	Code      string
	Title     string
	BatchSize int
	TaxCode   string
	Cost      float64
	Brand     string
	Status    AttributionPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionPlan) IsTerminal() bool {
	switch a.Status {
	case AttributionPlanStatusStopped:
		return true
	}
	return false
}

func (a *AttributionPlan) CanMoveTo(next AttributionPlanStatus) bool {
	switch a.Status {
	case AttributionPlanStatusIdle:
		return next == AttributionPlanStatusReady || next == AttributionPlanStatusStopped
	case AttributionPlanStatusWarming:
		return next == AttributionPlanStatusReady || next == AttributionPlanStatusStopped
	case AttributionPlanStatusReady:
		return next == AttributionPlanStatusStopped
	case AttributionPlanStatusDraining:
		return next == AttributionPlanStatusStopped
	}
	return false
}

func (a *AttributionPlan) MoveTo(next AttributionPlanStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution plan %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionPlan) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AttributionPlan) WeightedVolume() float64 {
	return math.Round(a.Cost*float64(a.BatchSize)*100) / 100
}

func (a *AttributionPlan) Copy() *AttributionPlan {
	return &AttributionPlan{
		Code:      a.Code,
		Title:     a.Title,
		BatchSize: a.BatchSize,
		TaxCode:   a.TaxCode,
		Cost:      a.Cost,
		Brand:     a.Brand,
		Status:    a.Status,
	}
}

func (a *AttributionPlan) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionPlan starts a attribution plan in status idle.
func NewAttributionPlan(code string, title string) *AttributionPlan {
	return &AttributionPlan{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		TaxCode:   "",
		Cost:      0.0,
		Brand:     "",
		Status:    AttributionPlanStatusIdle,
	}
}

// AttributionPlanRule is a rule a attribution plan must pass. Check returns its problems, or none.
type AttributionPlanRule interface {
	Check(item *AttributionPlan) []string
}

type AttributionPlanAllowedTaxCodeRule struct {
	Allowed []string
}

var _ AttributionPlanRule = (*AttributionPlanAllowedTaxCodeRule)(nil)

func (a *AttributionPlanAllowedTaxCodeRule) Check(item *AttributionPlan) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is not allowed", item.TaxCode)}
	}
	return []string{}
}

type AttributionPlanRequiredTaxCodeRule struct {
	Message string
}

var _ AttributionPlanRule = (*AttributionPlanRequiredTaxCodeRule)(nil)

func (a *AttributionPlanRequiredTaxCodeRule) Check(item *AttributionPlan) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionPlanCostRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionPlanRule = (*AttributionPlanCostRangeRule)(nil)

func (a *AttributionPlanCostRangeRule) Check(item *AttributionPlan) []string {
	value := item.Cost
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionPlanBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ AttributionPlanRule = (*AttributionPlanBatchSizeRangeRule)(nil)

func (a *AttributionPlanBatchSizeRangeRule) Check(item *AttributionPlan) []string {
	value := item.BatchSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionPlanCodeLengthRule struct {
	MaxLength int
}

var _ AttributionPlanRule = (*AttributionPlanCodeLengthRule)(nil)

func (a *AttributionPlanCodeLengthRule) Check(item *AttributionPlan) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionPlanRequiredCodeRule struct {
	Message string
}

var _ AttributionPlanRule = (*AttributionPlanRequiredCodeRule)(nil)

func (a *AttributionPlanRequiredCodeRule) Check(item *AttributionPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionPlanValidator runs every rule of a attribution plan.
type AttributionPlanValidator struct {
	Rules []AttributionPlanRule
}

func (a *AttributionPlanValidator) Validate(item *AttributionPlan) []string {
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

func (a *AttributionPlanValidator) RequireValid(item *AttributionPlan) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionPlanValidator) ValidateAll(items []*AttributionPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionPlanValidator() *AttributionPlanValidator {
	return &AttributionPlanValidator{
		Rules: []AttributionPlanRule{
			&AttributionPlanAllowedTaxCodeRule{Allowed: []string{"rolling"}},
			&AttributionPlanRequiredTaxCodeRule{Message: "attribution plan needs an entry"},
			&AttributionPlanCostRangeRule{Min: 1.6, Max: 1702.6},
			&AttributionPlanBatchSizeRangeRule{Min: 32, Max: 255},
			&AttributionPlanCodeLengthRule{MaxLength: 3600},
			&AttributionPlanRequiredCodeRule{Message: "attribution plan needs an entry"},
		},
	}
}

// AttributionPlanAdjuster is one step of the attribution plan calculation.
type AttributionPlanAdjuster interface {
	Describe() string
	Adjust(item *AttributionPlan, value float64) float64
}

type FlaggedAttributionPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionPlanAdjuster = (*FlaggedAttributionPlanAdjuster)(nil)

func (f *FlaggedAttributionPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionPlanAdjuster) Adjust(item *AttributionPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumAttributionPlanAdjuster struct {
	Minimum float64
}

var _ AttributionPlanAdjuster = (*MinimumAttributionPlanAdjuster)(nil)

func (m *MinimumAttributionPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionPlanAdjuster) Adjust(item *AttributionPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleAttributionPlanAdjuster struct {
	Factors map[string]float64
}

var _ AttributionPlanAdjuster = (*TitleAttributionPlanAdjuster)(nil)

func (tapa *TitleAttributionPlanAdjuster) Describe() string {
	return "by title"
}

func (tapa *TitleAttributionPlanAdjuster) Adjust(item *AttributionPlan, value float64) float64 {
	factor, ok := tapa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionPlanEngine runs the attribution plan steps in order and keeps a trace of each.
type AttributionPlanEngine struct {
	Steps   []AttributionPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionPlanEngine) Evaluate(item *AttributionPlan) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AttributionPlanEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionPlanEngine) EvaluateAll(items []*AttributionPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionPlanEngine(flagsValue *flags.Registry) *AttributionPlanEngine {
	return &AttributionPlanEngine{
		Steps: []AttributionPlanAdjuster{
			&FlaggedAttributionPlanAdjuster{Flags: flagsValue, Flag: "attribution-plan-rolling", Percent: -9.8},
			&MinimumAttributionPlanAdjuster{Minimum: 41.6},
			&TitleAttributionPlanAdjuster{Factors: map[string]float64{"south": 1.09, "retail": 1.01}},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 23543.5,
	}
}

func MergeAttributionPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAttributionPlan names the band a attribution plan score falls in.
func ClassifyAttributionPlan(score float64) string {
	if score < 28.1 {
		return "ok"
	}
	if score < 69.5 {
		return "medium"
	}
	return "high"
}
