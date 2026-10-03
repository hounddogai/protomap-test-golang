// Package rule holds the promo plan rule records of pricingops's promo plan work, and the rules, stores, and
// calculations around them.
package rule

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

// PromoPlanRuleStatus where a promo plan rule is in its life cycle.
type PromoPlanRuleStatus string

const (
	PromoPlanRuleStatusDraft     PromoPlanRuleStatus = "draft"
	PromoPlanRuleStatusPending   PromoPlanRuleStatus = "pending"
	PromoPlanRuleStatusActive    PromoPlanRuleStatus = "active"
	PromoPlanRuleStatusSuspended PromoPlanRuleStatus = "suspended"
	PromoPlanRuleStatusClosed    PromoPlanRuleStatus = "closed"
)

// PromoPlanRule is a promo plan rule as the promo plan team keeps it.
type PromoPlanRule struct {
	Code         string
	Label        string
	DiscountRate float64
	ReorderPoint int
	Category     string
	Visible      bool
	Pinned       bool
	Aisle        string
	Segment      string
	Status       PromoPlanRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanRule) IsTerminal() bool {
	switch p.Status {
	case PromoPlanRuleStatusClosed:
		return true
	}
	return false
}

func (p *PromoPlanRule) CanMoveTo(next PromoPlanRuleStatus) bool {
	switch p.Status {
	case PromoPlanRuleStatusDraft:
		switch next {
		case PromoPlanRuleStatusSuspended:
			return true
		}
		return false
	case PromoPlanRuleStatusPending:
		switch next {
		case PromoPlanRuleStatusActive, PromoPlanRuleStatusSuspended:
			return true
		}
		return false
	case PromoPlanRuleStatusActive:
		switch next {
		case PromoPlanRuleStatusSuspended, PromoPlanRuleStatusClosed:
			return true
		}
		return false
	case PromoPlanRuleStatusSuspended:
		return next == PromoPlanRuleStatusClosed
	}
	return false
}

func (p *PromoPlanRule) MoveTo(next PromoPlanRuleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan rule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanRule) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PromoPlanRule) ProjectedTotal() float64 {
	return math.Round((float64(p.ReorderPoint)+p.DiscountRate)*100) / 100
}

func (p *PromoPlanRule) Copy() *PromoPlanRule {
	return &PromoPlanRule{
		Code:         p.Code,
		Label:        p.Label,
		DiscountRate: p.DiscountRate,
		ReorderPoint: p.ReorderPoint,
		Category:     p.Category,
		Visible:      p.Visible,
		Pinned:       p.Pinned,
		Aisle:        p.Aisle,
		Segment:      p.Segment,
		Status:       p.Status,
	}
}

func (p *PromoPlanRule) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPromoPlanRule starts a promo plan rule in status draft.
func NewPromoPlanRule(code string, label string) *PromoPlanRule {
	return &PromoPlanRule{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		ReorderPoint: 0,
		Category:     "",
		Visible:      false,
		Pinned:       false,
		Aisle:        "",
		Segment:      "",
		Status:       PromoPlanRuleStatusDraft,
	}
}

// PromoPlanRuleRule is a rule a promo plan rule must pass. Check returns its problems, or none.
type PromoPlanRuleRule interface {
	Check(item *PromoPlanRule) []string
}

type PromoPlanRuleCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanRuleRule = (*PromoPlanRuleCodePrefixRule)(nil)

func (p *PromoPlanRuleCodePrefixRule) Check(item *PromoPlanRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PromoPlanRuleDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanRuleRule = (*PromoPlanRuleDiscountRateRangeRule)(nil)

func (p *PromoPlanRuleDiscountRateRangeRule) Check(item *PromoPlanRule) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanRuleCategoryLengthRule struct {
	MaxLength int
}

var _ PromoPlanRuleRule = (*PromoPlanRuleCategoryLengthRule)(nil)

func (p *PromoPlanRuleCategoryLengthRule) Check(item *PromoPlanRule) []string {
	size := len(item.Category)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanRuleCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanRuleRule = (*PromoPlanRuleCodeLengthRule)(nil)

func (p *PromoPlanRuleCodeLengthRule) Check(item *PromoPlanRule) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanRuleRequiredLabelRule struct {
	Message string
}

var _ PromoPlanRuleRule = (*PromoPlanRuleRequiredLabelRule)(nil)

func (p *PromoPlanRuleRequiredLabelRule) Check(item *PromoPlanRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanRuleRequiredCategoryRule struct {
	Message string
}

var _ PromoPlanRuleRule = (*PromoPlanRuleRequiredCategoryRule)(nil)

func (p *PromoPlanRuleRequiredCategoryRule) Check(item *PromoPlanRule) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanRuleValidator runs every rule of a promo plan rule.
type PromoPlanRuleValidator struct {
	Rules []PromoPlanRuleRule
}

func (p *PromoPlanRuleValidator) Validate(item *PromoPlanRule) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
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

func (p *PromoPlanRuleValidator) RequireValid(item *PromoPlanRule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanRuleValidator) ValidateAll(items []*PromoPlanRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanRuleValidator() *PromoPlanRuleValidator {
	return &PromoPlanRuleValidator{
		Rules: []PromoPlanRuleRule{
			&PromoPlanRuleCodePrefixRule{Prefix: "Q"},
			&PromoPlanRuleDiscountRateRangeRule{Min: 2.6, Max: 2022.1},
			&PromoPlanRuleCategoryLengthRule{MaxLength: 255},
			&PromoPlanRuleCodeLengthRule{MaxLength: 80},
			&PromoPlanRuleRequiredLabelRule{Message: "promo plan rule needs a value"},
			&PromoPlanRuleRequiredCategoryRule{Message: "promo plan rule needs an entry"},
		},
	}
}

// PromoPlanRuleStep is one step of the promo plan rule calculation.
type PromoPlanRuleStep interface {
	Describe() string
	Adjust(item *PromoPlanRule, value float64) float64
}

type RoundingPromoPlanRuleAdjuster struct {
	Step float64
}

var _ PromoPlanRuleStep = (*RoundingPromoPlanRuleAdjuster)(nil)

func (r *RoundingPromoPlanRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanRuleAdjuster) Adjust(item *PromoPlanRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPromoPlanRuleAdjuster struct {
	Percent float64
}

var _ PromoPlanRuleStep = (*PercentPromoPlanRuleAdjuster)(nil)

func (p *PercentPromoPlanRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanRuleAdjuster) Adjust(item *PromoPlanRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPromoPlanRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanRuleStep = (*FlaggedPromoPlanRuleAdjuster)(nil)

func (f *FlaggedPromoPlanRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanRuleAdjuster) Adjust(item *PromoPlanRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PromoPlanRuleEngine runs the promo plan rule steps in order and keeps a trace of each.
type PromoPlanRuleEngine struct {
	Steps   []PromoPlanRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanRuleEngine) Run(item *PromoPlanRule) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PromoPlanRuleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanRuleEngine) EvaluateAll(items []*PromoPlanRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPromoPlanRuleEngine(flagsValue *flags.Registry) *PromoPlanRuleEngine {
	return &PromoPlanRuleEngine{
		Steps: []PromoPlanRuleStep{
			&RoundingPromoPlanRuleAdjuster{Step: 0.25},
			&PercentPromoPlanRuleAdjuster{Percent: -4.0},
			&FlaggedPromoPlanRuleAdjuster{Flags: flagsValue, Flag: "promo-plan-rule-manual", Percent: 4.7},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 75973.5,
	}
}

// ProbePromoPlanRule runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanRule() int {
	policy := retry.DefaultPolicy("promo-plan-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePromoPlanRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
