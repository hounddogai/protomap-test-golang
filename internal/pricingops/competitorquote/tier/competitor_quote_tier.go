// Package tier holds the competitor quote tier records of pricingops's competitor quote work, and the rules,
// stores, and calculations around them.
package tier

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteTierStatus where a competitor quote tier is in its life cycle.
type CompetitorQuoteTierStatus string

const (
	CompetitorQuoteTierStatusPlanned    CompetitorQuoteTierStatus = "planned"
	CompetitorQuoteTierStatusScheduled  CompetitorQuoteTierStatus = "scheduled"
	CompetitorQuoteTierStatusInProgress CompetitorQuoteTierStatus = "in_progress"
	CompetitorQuoteTierStatusCompleted  CompetitorQuoteTierStatus = "completed"
	CompetitorQuoteTierStatusCancelled  CompetitorQuoteTierStatus = "cancelled"
)

// CompetitorQuoteTier is one competitor quote tier, with what the planners need to act on it.
type CompetitorQuoteTier struct {
	Code     string
	Label    string
	Priority int
	Title    string
	SKU      string
	Name     string
	Status   CompetitorQuoteTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteTier) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteTierStatusCancelled:
		return true
	}
	return false
}

func (c *CompetitorQuoteTier) CanMoveTo(next CompetitorQuoteTierStatus) bool {
	switch c.Status {
	case CompetitorQuoteTierStatusPlanned:
		switch next {
		case CompetitorQuoteTierStatusScheduled:
			return true
		}
		return false
	case CompetitorQuoteTierStatusScheduled:
		return next == CompetitorQuoteTierStatusCompleted
	case CompetitorQuoteTierStatusInProgress:
		return next == CompetitorQuoteTierStatusCompleted
	case CompetitorQuoteTierStatusCompleted:
		switch next {
		case CompetitorQuoteTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteTier) MoveTo(next CompetitorQuoteTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "competitor quote tier", c.Code)
}

func (c *CompetitorQuoteTier) MeasuredValue() float64 {
	return float64(c.Priority)
}

func (c *CompetitorQuoteTier) Copy() *CompetitorQuoteTier {
	return &CompetitorQuoteTier{
		Code:     c.Code,
		Label:    c.Label,
		Priority: c.Priority,
		Title:    c.Title,
		SKU:      c.SKU,
		Name:     c.Name,
		Status:   c.Status,
	}
}

func (c *CompetitorQuoteTier) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCompetitorQuoteTier starts a competitor quote tier in status planned.
func NewCompetitorQuoteTier(code string, label string) *CompetitorQuoteTier {
	return &CompetitorQuoteTier{
		Code:     code,
		Label:    label,
		Priority: 0,
		Title:    "",
		SKU:      "",
		Name:     "",
		Status:   CompetitorQuoteTierStatusPlanned,
	}
}

// CompetitorQuoteTierRule is a rule a competitor quote tier must pass. Check returns its problems, or none.
type CompetitorQuoteTierRule interface {
	Check(item *CompetitorQuoteTier) []string
}

type CompetitorQuoteTierRequiredSKURule struct {
	Message string
}

var _ CompetitorQuoteTierRule = (*CompetitorQuoteTierRequiredSKURule)(nil)

func (c *CompetitorQuoteTierRequiredSKURule) Check(item *CompetitorQuoteTier) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteTierAllowedSKURule struct {
	Allowed []string
}

var _ CompetitorQuoteTierRule = (*CompetitorQuoteTierAllowedSKURule)(nil)

func (c *CompetitorQuoteTierAllowedSKURule) Check(item *CompetitorQuoteTier) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is duplicated", item.SKU)}
	}
	return []string{}
}

type CompetitorQuoteTierLabelLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteTierRule = (*CompetitorQuoteTierLabelLengthRule)(nil)

func (c *CompetitorQuoteTierLabelLengthRule) Check(item *CompetitorQuoteTier) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteTierPriorityRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteTierRule = (*CompetitorQuoteTierPriorityRangeRule)(nil)

func (c *CompetitorQuoteTierPriorityRangeRule) Check(item *CompetitorQuoteTier) []string {
	value := item.Priority
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, c.Max))
	}
	return problems
}

// CompetitorQuoteTierValidator runs every rule of a competitor quote tier.
type CompetitorQuoteTierValidator struct {
	Rules []CompetitorQuoteTierRule
}

func (c *CompetitorQuoteTierValidator) Validate(item *CompetitorQuoteTier) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteTierValidator) RequireValid(item *CompetitorQuoteTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteTierValidator) ValidateAll(items []*CompetitorQuoteTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteTierValidator() *CompetitorQuoteTierValidator {
	return &CompetitorQuoteTierValidator{
		Rules: []CompetitorQuoteTierRule{
			&CompetitorQuoteTierRequiredSKURule{Message: "competitor quote tier needs an entry"},
			&CompetitorQuoteTierAllowedSKURule{Allowed: []string{}},
			&CompetitorQuoteTierLabelLengthRule{MaxLength: 80},
			&CompetitorQuoteTierPriorityRangeRule{Min: 255, Max: 3600},
		},
	}
}

func CompetitorQuoteTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func CompetitorQuoteTierBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeCompetitorQuoteTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
