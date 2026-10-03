package template

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackNoticeStatus where a chargeback notice is in its life cycle.
type ChargebackNoticeStatus string

const (
	ChargebackNoticeStatusPlanned    ChargebackNoticeStatus = "planned"
	ChargebackNoticeStatusScheduled  ChargebackNoticeStatus = "scheduled"
	ChargebackNoticeStatusInProgress ChargebackNoticeStatus = "in_progress"
	ChargebackNoticeStatusCompleted  ChargebackNoticeStatus = "completed"
	ChargebackNoticeStatusCancelled  ChargebackNoticeStatus = "cancelled"
)

// ChargebackNotice is a chargeback notice. Its code is unique within a tenant.
type ChargebackNotice struct {
	Code         string
	Title        string
	ReorderPoint int
	Quantity     int
	Phone        string
	Visible      bool
	Unit         string
	DiscountRate float64
	Weight       float64
	Status       ChargebackNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackNotice) IsTerminal() bool {
	switch c.Status {
	case ChargebackNoticeStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackNotice) CanMoveTo(next ChargebackNoticeStatus) bool {
	switch c.Status {
	case ChargebackNoticeStatusPlanned:
		return next == ChargebackNoticeStatusInProgress
	case ChargebackNoticeStatusScheduled:
		switch next {
		case ChargebackNoticeStatusCancelled:
			return true
		}
		return false
	case ChargebackNoticeStatusInProgress:
		switch next {
		case ChargebackNoticeStatusCancelled:
			return true
		}
		return false
	case ChargebackNoticeStatusCompleted:
		return next == ChargebackNoticeStatusCancelled
	}
	return false
}

func (c *ChargebackNotice) MoveTo(next ChargebackNoticeStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback notice %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackNotice) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ChargebackNotice) WeightedValue() float64 {
	return math.Round((float64(c.Quantity)+float64(c.ReorderPoint))*100) / 100
}

func (c *ChargebackNotice) Copy() *ChargebackNotice {
	return &ChargebackNotice{
		Code:         c.Code,
		Title:        c.Title,
		ReorderPoint: c.ReorderPoint,
		Quantity:     c.Quantity,
		Phone:        c.Phone,
		Visible:      c.Visible,
		Unit:         c.Unit,
		DiscountRate: c.DiscountRate,
		Weight:       c.Weight,
		Status:       c.Status,
	}
}

func (c *ChargebackNotice) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewChargebackNotice starts a chargeback notice in status planned.
func NewChargebackNotice(code string, title string) *ChargebackNotice {
	return &ChargebackNotice{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Quantity:     0,
		Phone:        "",
		Visible:      false,
		Unit:         "",
		DiscountRate: 0.0,
		Weight:       0.0,
		Status:       ChargebackNoticeStatusPlanned,
	}
}

// ChargebackNoticeRule is a rule a chargeback notice must pass. Check returns its problems, or none.
type ChargebackNoticeRule interface {
	Check(item *ChargebackNotice) []string
}

type ChargebackNoticeRequiredCodeRule struct {
	Message string
}

var _ ChargebackNoticeRule = (*ChargebackNoticeRequiredCodeRule)(nil)

func (c *ChargebackNoticeRequiredCodeRule) Check(item *ChargebackNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackNoticeAllowedTitleRule struct {
	Allowed []string
}

var _ ChargebackNoticeRule = (*ChargebackNoticeAllowedTitleRule)(nil)

func (c *ChargebackNoticeAllowedTitleRule) Check(item *ChargebackNotice) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

type ChargebackNoticeCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackNoticeRule = (*ChargebackNoticeCodeLengthRule)(nil)

func (c *ChargebackNoticeCodeLengthRule) Check(item *ChargebackNotice) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackNoticeRequiredUnitRule struct {
	Message string
}

var _ ChargebackNoticeRule = (*ChargebackNoticeRequiredUnitRule)(nil)

func (c *ChargebackNoticeRequiredUnitRule) Check(item *ChargebackNotice) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackNoticeDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackNoticeRule = (*ChargebackNoticeDiscountRateRangeRule)(nil)

func (c *ChargebackNoticeDiscountRateRangeRule) Check(item *ChargebackNotice) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, c.Max))
	}
	return problems
}

// ChargebackNoticeValidator runs every rule of a chargeback notice.
type ChargebackNoticeValidator struct {
	Rules []ChargebackNoticeRule
}

func (c *ChargebackNoticeValidator) Validate(item *ChargebackNotice) []string {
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

func (c *ChargebackNoticeValidator) RequireValid(item *ChargebackNotice) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackNoticeValidator) ValidateAll(items []*ChargebackNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackNoticeValidator() *ChargebackNoticeValidator {
	return &ChargebackNoticeValidator{
		Rules: []ChargebackNoticeRule{
			&ChargebackNoticeRequiredCodeRule{Message: "chargeback notice needs a value"},
			&ChargebackNoticeAllowedTitleRule{Allowed: []string{}},
			&ChargebackNoticeCodeLengthRule{MaxLength: 64},
			&ChargebackNoticeRequiredUnitRule{Message: "chargeback notice needs this field"},
			&ChargebackNoticeDiscountRateRangeRule{Min: 2.2, Max: 176.6},
		},
	}
}

// ChargebackNoticeBudgetFit counts how many amounts fit in a budget of 50300.0, in order.
func ChargebackNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50300.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChargebackNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
