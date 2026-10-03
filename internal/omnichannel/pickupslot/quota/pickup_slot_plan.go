package quota

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotPlanStatus where a pickup slot plan is in its life cycle.
type PickupSlotPlanStatus string

const (
	PickupSlotPlanStatusPlanned    PickupSlotPlanStatus = "planned"
	PickupSlotPlanStatusScheduled  PickupSlotPlanStatus = "scheduled"
	PickupSlotPlanStatusInProgress PickupSlotPlanStatus = "in_progress"
	PickupSlotPlanStatusCompleted  PickupSlotPlanStatus = "completed"
	PickupSlotPlanStatusCancelled  PickupSlotPlanStatus = "cancelled"
)

// PickupSlotPlan is one pickup slot plan, with what the planners need to act on it.
type PickupSlotPlan struct {
	Code         string
	Name         string
	Limit        int
	TaxCode      string
	Ceiling      float64
	LeadTimeDays int
	Label        string
	Currency     string
	Summary      string
	Discount     float64
	Attempts     int
	Status       PickupSlotPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotPlan) IsTerminal() bool {
	switch p.Status {
	case PickupSlotPlanStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotPlan) CanMoveTo(next PickupSlotPlanStatus) bool {
	switch p.Status {
	case PickupSlotPlanStatusPlanned:
		switch next {
		case PickupSlotPlanStatusScheduled, PickupSlotPlanStatusCompleted:
			return true
		}
		return false
	case PickupSlotPlanStatusScheduled:
		return next == PickupSlotPlanStatusInProgress || next == PickupSlotPlanStatusCompleted
	case PickupSlotPlanStatusInProgress:
		return next == PickupSlotPlanStatusCompleted || next == PickupSlotPlanStatusCancelled
	case PickupSlotPlanStatusCompleted:
		return next == PickupSlotPlanStatusCancelled
	}
	return false
}

func (p *PickupSlotPlan) MoveTo(next PickupSlotPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotPlan) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "pickup slot plan", p.Code)
}

func (p *PickupSlotPlan) NetExposure() float64 {
	return math.Round((p.Ceiling-float64(p.Attempts))*100) / 100
}

func (p *PickupSlotPlan) Copy() *PickupSlotPlan {
	return &PickupSlotPlan{
		Code:         p.Code,
		Name:         p.Name,
		Limit:        p.Limit,
		TaxCode:      p.TaxCode,
		Ceiling:      p.Ceiling,
		LeadTimeDays: p.LeadTimeDays,
		Label:        p.Label,
		Currency:     p.Currency,
		Summary:      p.Summary,
		Discount:     p.Discount,
		Attempts:     p.Attempts,
		Status:       p.Status,
	}
}

func (p *PickupSlotPlan) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotPlan starts a pickup slot plan in status planned.
func NewPickupSlotPlan(code string, name string) *PickupSlotPlan {
	return &PickupSlotPlan{
		Code:         code,
		Name:         name,
		Limit:        0,
		TaxCode:      "",
		Ceiling:      0.0,
		LeadTimeDays: 0,
		Label:        "",
		Currency:     "",
		Summary:      "",
		Discount:     0.0,
		Attempts:     0,
		Status:       PickupSlotPlanStatusPlanned,
	}
}

// PickupSlotPlanRule is a rule a pickup slot plan must pass. Check returns its problems, or none.
type PickupSlotPlanRule interface {
	Check(item *PickupSlotPlan) []string
}

type PickupSlotPlanLimitRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotPlanRule = (*PickupSlotPlanLimitRangeRule)(nil)

func (p *PickupSlotPlanLimitRangeRule) Check(item *PickupSlotPlan) []string {
	value := item.Limit
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotPlanCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotPlanRule = (*PickupSlotPlanCodeLengthRule)(nil)

func (p *PickupSlotPlanCodeLengthRule) Check(item *PickupSlotPlan) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotPlanDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotPlanRule = (*PickupSlotPlanDiscountRangeRule)(nil)

func (p *PickupSlotPlanDiscountRangeRule) Check(item *PickupSlotPlan) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

// PickupSlotPlanValidator runs every rule of a pickup slot plan.
type PickupSlotPlanValidator struct {
	Rules []PickupSlotPlanRule
}

func (p *PickupSlotPlanValidator) Validate(item *PickupSlotPlan) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PickupSlotPlanValidator) RequireValid(item *PickupSlotPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotPlanValidator) ValidateAll(items []*PickupSlotPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotPlanValidator() *PickupSlotPlanValidator {
	return &PickupSlotPlanValidator{
		Rules: []PickupSlotPlanRule{
			&PickupSlotPlanLimitRangeRule{Min: 64, Max: 3600},
			&PickupSlotPlanCodeLengthRule{MaxLength: 80},
			&PickupSlotPlanDiscountRangeRule{Min: 7.1, Max: 273.8},
		},
	}
}

// PickupSlotPlanBudgetFit counts how many amounts fit in a budget of 21044.0, in order.
func PickupSlotPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21044.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePickupSlotPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PickupSlotPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
