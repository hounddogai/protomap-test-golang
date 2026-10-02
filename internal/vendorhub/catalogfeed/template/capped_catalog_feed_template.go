// Package template holds the capped catalog feed template records of vendorhub's catalog feed work, and the
// rules, stores, and calculations around them.
package template

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedCatalogFeedTemplateStatus where a capped catalog feed template is in its life cycle.
type CappedCatalogFeedTemplateStatus string

const (
	CappedCatalogFeedTemplateStatusNew     CappedCatalogFeedTemplateStatus = "new"
	CappedCatalogFeedTemplateStatusQueued  CappedCatalogFeedTemplateStatus = "queued"
	CappedCatalogFeedTemplateStatusRunning CappedCatalogFeedTemplateStatus = "running"
	CappedCatalogFeedTemplateStatusDone    CappedCatalogFeedTemplateStatus = "done"
	CappedCatalogFeedTemplateStatusFailed  CappedCatalogFeedTemplateStatus = "failed"
)

// CappedCatalogFeedTemplate is a capped catalog feed template. Its code is unique within a tenant.
type CappedCatalogFeedTemplate struct {
	Code      string
	Label     string
	Notes     string
	Priority  int
	UnitPrice float64
	Status    CappedCatalogFeedTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCatalogFeedTemplate) IsTerminal() bool {
	switch c.Status {
	case CappedCatalogFeedTemplateStatusFailed:
		return true
	}
	return false
}

func (c *CappedCatalogFeedTemplate) CanMoveTo(next CappedCatalogFeedTemplateStatus) bool {
	switch c.Status {
	case CappedCatalogFeedTemplateStatusNew:
		return next == CappedCatalogFeedTemplateStatusRunning || next == CappedCatalogFeedTemplateStatusDone
	case CappedCatalogFeedTemplateStatusQueued:
		return next == CappedCatalogFeedTemplateStatusDone || next == CappedCatalogFeedTemplateStatusFailed
	case CappedCatalogFeedTemplateStatusRunning:
		return next == CappedCatalogFeedTemplateStatusDone || next == CappedCatalogFeedTemplateStatusFailed
	case CappedCatalogFeedTemplateStatusDone:
		return next == CappedCatalogFeedTemplateStatusFailed
	}
	return false
}

func (c *CappedCatalogFeedTemplate) MoveTo(next CappedCatalogFeedTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped catalog feed template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedCatalogFeedTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CappedCatalogFeedTemplate) WeightedValue() float64 {
	return math.Round((c.UnitPrice+float64(c.Priority))*100) / 100
}

func (c *CappedCatalogFeedTemplate) Copy() *CappedCatalogFeedTemplate {
	return &CappedCatalogFeedTemplate{
		Code:      c.Code,
		Label:     c.Label,
		Notes:     c.Notes,
		Priority:  c.Priority,
		UnitPrice: c.UnitPrice,
		Status:    c.Status,
	}
}

func (c *CappedCatalogFeedTemplate) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedCatalogFeedTemplate starts a capped catalog feed template in status new.
func NewCappedCatalogFeedTemplate(code string, label string) *CappedCatalogFeedTemplate {
	return &CappedCatalogFeedTemplate{
		Code:      code,
		Label:     label,
		Notes:     "",
		Priority:  0,
		UnitPrice: 0.0,
		Status:    CappedCatalogFeedTemplateStatusNew,
	}
}

// CappedCatalogFeedTemplateRule is a rule a capped catalog feed template must pass. Check returns its
// problems, or none.
type CappedCatalogFeedTemplateRule interface {
	Check(item *CappedCatalogFeedTemplate) []string
}

type CappedCatalogFeedTemplateNotesLengthRule struct {
	MaxLength int
}

var _ CappedCatalogFeedTemplateRule = (*CappedCatalogFeedTemplateNotesLengthRule)(nil)

func (c *CappedCatalogFeedTemplateNotesLengthRule) Check(item *CappedCatalogFeedTemplate) []string {
	size := len(item.Notes)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedCatalogFeedTemplateAllowedNotesRule struct {
	Allowed []string
}

var _ CappedCatalogFeedTemplateRule = (*CappedCatalogFeedTemplateAllowedNotesRule)(nil)

func (c *CappedCatalogFeedTemplateAllowedNotesRule) Check(item *CappedCatalogFeedTemplate) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is unknown", item.Notes)}
	}
	return []string{}
}

type CappedCatalogFeedTemplateUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CappedCatalogFeedTemplateRule = (*CappedCatalogFeedTemplateUnitPriceRangeRule)(nil)

func (c *CappedCatalogFeedTemplateUnitPriceRangeRule) Check(item *CappedCatalogFeedTemplate) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, c.Max))
	}
	return problems
}

type CappedCatalogFeedTemplateRequiredNotesRule struct {
	Message string
}

var _ CappedCatalogFeedTemplateRule = (*CappedCatalogFeedTemplateRequiredNotesRule)(nil)

func (c *CappedCatalogFeedTemplateRequiredNotesRule) Check(item *CappedCatalogFeedTemplate) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedCatalogFeedTemplateValidator runs every rule of a capped catalog feed template.
type CappedCatalogFeedTemplateValidator struct {
	Rules []CappedCatalogFeedTemplateRule
}

func (c *CappedCatalogFeedTemplateValidator) Validate(item *CappedCatalogFeedTemplate) []string {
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

func (c *CappedCatalogFeedTemplateValidator) RequireValid(item *CappedCatalogFeedTemplate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCatalogFeedTemplateValidator) ValidateAll(items []*CappedCatalogFeedTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCatalogFeedTemplateValidator() *CappedCatalogFeedTemplateValidator {
	return &CappedCatalogFeedTemplateValidator{
		Rules: []CappedCatalogFeedTemplateRule{
			&CappedCatalogFeedTemplateNotesLengthRule{MaxLength: 64},
			&CappedCatalogFeedTemplateAllowedNotesRule{Allowed: []string{}},
			&CappedCatalogFeedTemplateUnitPriceRangeRule{Min: 6.7, Max: 635.6},
			&CappedCatalogFeedTemplateRequiredNotesRule{
				Message: "capped catalog feed template needs this field",
			},
		},
	}
}

// CappedCatalogFeedTemplateModifier is one step of the capped catalog feed template calculation.
type CappedCatalogFeedTemplateModifier interface {
	Describe() string
	Adjust(item *CappedCatalogFeedTemplate, value float64) float64
}

type CapCappedCatalogFeedTemplateAdjuster struct {
	Cap float64
}

var _ CappedCatalogFeedTemplateModifier = (*CapCappedCatalogFeedTemplateAdjuster)(nil)

func (c *CapCappedCatalogFeedTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedCatalogFeedTemplateAdjuster) Adjust(item *CappedCatalogFeedTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type CappedCatalogFeedTemplatePriorityOffsetAdjuster struct {
	Weight float64
}

var _ CappedCatalogFeedTemplateModifier = (*CappedCatalogFeedTemplatePriorityOffsetAdjuster)(nil)

func (c *CappedCatalogFeedTemplatePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", c.Weight)
}

func (c *CappedCatalogFeedTemplatePriorityOffsetAdjuster) Adjust(item *CappedCatalogFeedTemplate, value float64) float64 {
	return value + float64(item.Priority)*c.Weight
}

type PercentCappedCatalogFeedTemplateAdjuster struct {
	Percent float64
}

var _ CappedCatalogFeedTemplateModifier = (*PercentCappedCatalogFeedTemplateAdjuster)(nil)

func (p *PercentCappedCatalogFeedTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedCatalogFeedTemplateAdjuster) Adjust(item *CappedCatalogFeedTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CappedCatalogFeedTemplateEngine runs the capped catalog feed template steps in order and keeps a trace of
// each.
type CappedCatalogFeedTemplateEngine struct {
	Steps   []CappedCatalogFeedTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedCatalogFeedTemplateEngine) Price(item *CappedCatalogFeedTemplate) float64 {
	current := item.WeightedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedCatalogFeedTemplateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedCatalogFeedTemplateEngine) EvaluateAll(items []*CappedCatalogFeedTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedCatalogFeedTemplateEngine() *CappedCatalogFeedTemplateEngine {
	return &CappedCatalogFeedTemplateEngine{
		Steps: []CappedCatalogFeedTemplateModifier{
			&CapCappedCatalogFeedTemplateAdjuster{Cap: 10974.0},
			&CappedCatalogFeedTemplatePriorityOffsetAdjuster{Weight: 1.59},
			&PercentCappedCatalogFeedTemplateAdjuster{Percent: -12.9},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 31830.8,
	}
}

// CappedCatalogFeedTemplateBudgetFit counts how many amounts fit in a budget of 46303.0, in order.
func CappedCatalogFeedTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46303.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedCatalogFeedTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedCatalogFeedTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeCappedCatalogFeedTemplateCode puts a capped catalog feed template code in its canonical CCFT-
// form.
func NormalizeCappedCatalogFeedTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CCFT-") {
		return clean
	}
	return fmt.Sprintf("CCFT-%v", strings.ReplaceAll(clean, " ", "-"))
}
