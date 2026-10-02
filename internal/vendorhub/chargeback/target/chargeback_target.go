// Package target holds the chargeback target records of vendorhub's chargeback work, and the rules, stores,
// and calculations around them.
package target

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackTargetStatus where a chargeback target is in its life cycle.
type ChargebackTargetStatus string

const (
	ChargebackTargetStatusPlanned    ChargebackTargetStatus = "planned"
	ChargebackTargetStatusScheduled  ChargebackTargetStatus = "scheduled"
	ChargebackTargetStatusInProgress ChargebackTargetStatus = "in_progress"
	ChargebackTargetStatusCompleted  ChargebackTargetStatus = "completed"
	ChargebackTargetStatusCancelled  ChargebackTargetStatus = "cancelled"
)

// ChargebackTarget is a chargeback target. Its code is unique within a tenant.
type ChargebackTarget struct {
	Code        string
	Label       string
	Source      string
	Description string
	Priority    int
	EndsAt      int
	TaxCode     string
	Ceiling     float64
	Aisle       string
	BatchSize   int
	Status      ChargebackTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackTarget) IsTerminal() bool {
	switch c.Status {
	case ChargebackTargetStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackTarget) CanMoveTo(next ChargebackTargetStatus) bool {
	switch c.Status {
	case ChargebackTargetStatusPlanned:
		return next == ChargebackTargetStatusScheduled || next == ChargebackTargetStatusInProgress
	case ChargebackTargetStatusScheduled:
		switch next {
		case ChargebackTargetStatusCompleted:
			return true
		}
		return false
	case ChargebackTargetStatusInProgress:
		switch next {
		case ChargebackTargetStatusCompleted, ChargebackTargetStatusCancelled:
			return true
		}
		return false
	case ChargebackTargetStatusCompleted:
		switch next {
		case ChargebackTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackTarget) MoveTo(next ChargebackTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackTarget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ChargebackTarget) AdjustedTotal() float64 {
	return math.Round((float64(c.BatchSize)+float64(c.Priority))*100) / 100
}

func (c *ChargebackTarget) Copy() *ChargebackTarget {
	return &ChargebackTarget{
		Code:        c.Code,
		Label:       c.Label,
		Source:      c.Source,
		Description: c.Description,
		Priority:    c.Priority,
		EndsAt:      c.EndsAt,
		TaxCode:     c.TaxCode,
		Ceiling:     c.Ceiling,
		Aisle:       c.Aisle,
		BatchSize:   c.BatchSize,
		Status:      c.Status,
	}
}

func (c *ChargebackTarget) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChargebackTarget starts a chargeback target in status planned.
func NewChargebackTarget(code string, label string) *ChargebackTarget {
	return &ChargebackTarget{
		Code:        code,
		Label:       label,
		Source:      "",
		Description: "",
		Priority:    0,
		EndsAt:      0,
		TaxCode:     "",
		Ceiling:     0.0,
		Aisle:       "",
		BatchSize:   0,
		Status:      ChargebackTargetStatusPlanned,
	}
}

// ChargebackTargetRule is a rule a chargeback target must pass. Check returns its problems, or none.
type ChargebackTargetRule interface {
	Check(item *ChargebackTarget) []string
}

type ChargebackTargetRequiredLabelRule struct {
	Message string
}

var _ ChargebackTargetRule = (*ChargebackTargetRequiredLabelRule)(nil)

func (c *ChargebackTargetRequiredLabelRule) Check(item *ChargebackTarget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackTargetSourceLengthRule struct {
	MaxLength int
}

var _ ChargebackTargetRule = (*ChargebackTargetSourceLengthRule)(nil)

func (c *ChargebackTargetSourceLengthRule) Check(item *ChargebackTarget) []string {
	size := len(item.Source)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackTargetDescriptionLengthRule struct {
	MaxLength int
}

var _ ChargebackTargetRule = (*ChargebackTargetDescriptionLengthRule)(nil)

func (c *ChargebackTargetDescriptionLengthRule) Check(item *ChargebackTarget) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackTargetValidator runs every rule of a chargeback target.
type ChargebackTargetValidator struct {
	Rules []ChargebackTargetRule
}

func (c *ChargebackTargetValidator) Validate(item *ChargebackTarget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackTargetValidator) RequireValid(item *ChargebackTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackTargetValidator) ValidateAll(items []*ChargebackTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackTargetValidator() *ChargebackTargetValidator {
	return &ChargebackTargetValidator{
		Rules: []ChargebackTargetRule{
			&ChargebackTargetRequiredLabelRule{Message: "chargeback target needs an entry"},
			&ChargebackTargetSourceLengthRule{MaxLength: 16},
			&ChargebackTargetDescriptionLengthRule{MaxLength: 1000},
		},
	}
}

// ProbeChargebackTarget runs the default retry policy against a probe that succeeds late.
func ProbeChargebackTarget() int {
	policy := retry.DefaultPolicy("chargeback-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeChargebackTargetCode puts a chargeback target code in its canonical CT- form.
func NormalizeChargebackTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CT-") {
		return clean
	}
	return fmt.Sprintf("CT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ChargebackTargetBudgetFit counts how many amounts fit in a budget of 10443.0, in order.
func ChargebackTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 10443.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChargebackTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
