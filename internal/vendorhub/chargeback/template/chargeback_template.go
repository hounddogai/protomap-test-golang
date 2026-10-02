// Package template holds the chargeback template records of vendorhub's chargeback work, and the rules,
// stores, and calculations around them.
package template

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackTemplateStatus where a chargeback template is in its life cycle.
type ChargebackTemplateStatus string

const (
	ChargebackTemplateStatusProposed  ChargebackTemplateStatus = "proposed"
	ChargebackTemplateStatusApproved  ChargebackTemplateStatus = "approved"
	ChargebackTemplateStatusRejected  ChargebackTemplateStatus = "rejected"
	ChargebackTemplateStatusWithdrawn ChargebackTemplateStatus = "withdrawn"
)

// ChargebackTemplate is the record of a chargeback template and its current status.
type ChargebackTemplate struct {
	Code      string
	Title     string
	StoreID   string
	Threshold float64
	SKU       string
	BatchSize int
	Phone     string
	CreatedAt int
	Status    ChargebackTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackTemplate) IsTerminal() bool {
	switch c.Status {
	case ChargebackTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChargebackTemplate) CanMoveTo(next ChargebackTemplateStatus) bool {
	switch c.Status {
	case ChargebackTemplateStatusProposed:
		switch next {
		case ChargebackTemplateStatusWithdrawn:
			return true
		}
		return false
	case ChargebackTemplateStatusApproved:
		switch next {
		case ChargebackTemplateStatusRejected:
			return true
		}
		return false
	case ChargebackTemplateStatusRejected:
		switch next {
		case ChargebackTemplateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackTemplate) MoveTo(next ChargebackTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackTemplate) Label() string {
	return fmt.Sprintf("%v %v", "chargeback template", c.Code)
}

func (c *ChargebackTemplate) NetValue() float64 {
	return math.Round(float64(c.CreatedAt)*c.Threshold*100) / 100
}

func (c *ChargebackTemplate) Copy() *ChargebackTemplate {
	return &ChargebackTemplate{
		Code:      c.Code,
		Title:     c.Title,
		StoreID:   c.StoreID,
		Threshold: c.Threshold,
		SKU:       c.SKU,
		BatchSize: c.BatchSize,
		Phone:     c.Phone,
		CreatedAt: c.CreatedAt,
		Status:    c.Status,
	}
}

func (c *ChargebackTemplate) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackTemplate starts a chargeback template in status proposed.
func NewChargebackTemplate(code string, title string) *ChargebackTemplate {
	return &ChargebackTemplate{
		Code:      code,
		Title:     title,
		StoreID:   "",
		Threshold: 0.0,
		SKU:       "",
		BatchSize: 0,
		Phone:     "",
		CreatedAt: 0,
		Status:    ChargebackTemplateStatusProposed,
	}
}

// ChargebackTemplateRule is a rule a chargeback template must pass. Check returns its problems, or none.
type ChargebackTemplateRule interface {
	Check(item *ChargebackTemplate) []string
}

type ChargebackTemplateRequiredCodeRule struct {
	Message string
}

var _ ChargebackTemplateRule = (*ChargebackTemplateRequiredCodeRule)(nil)

func (c *ChargebackTemplateRequiredCodeRule) Check(item *ChargebackTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackTemplateThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackTemplateRule = (*ChargebackTemplateThresholdRangeRule)(nil)

func (c *ChargebackTemplateThresholdRangeRule) Check(item *ChargebackTemplate) []string {
	value := item.Threshold
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackTemplateRequiredStoreIDRule struct {
	Message string
}

var _ ChargebackTemplateRule = (*ChargebackTemplateRequiredStoreIDRule)(nil)

func (c *ChargebackTemplateRequiredStoreIDRule) Check(item *ChargebackTemplate) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackTemplateRequiredTitleRule struct {
	Message string
}

var _ ChargebackTemplateRule = (*ChargebackTemplateRequiredTitleRule)(nil)

func (c *ChargebackTemplateRequiredTitleRule) Check(item *ChargebackTemplate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackTemplateValidator runs every rule of a chargeback template.
type ChargebackTemplateValidator struct {
	Rules []ChargebackTemplateRule
}

func (c *ChargebackTemplateValidator) Validate(item *ChargebackTemplate) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackTemplateValidator) RequireValid(item *ChargebackTemplate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackTemplateValidator) ValidateAll(items []*ChargebackTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackTemplateValidator() *ChargebackTemplateValidator {
	return &ChargebackTemplateValidator{
		Rules: []ChargebackTemplateRule{
			&ChargebackTemplateRequiredCodeRule{Message: "chargeback template needs this field"},
			&ChargebackTemplateThresholdRangeRule{Min: 0.5, Max: 689.8},
			&ChargebackTemplateRequiredStoreIDRule{Message: "chargeback template needs a value"},
			&ChargebackTemplateRequiredTitleRule{Message: "chargeback template needs this field"},
		},
	}
}

// ProbeChargebackTemplate runs the default retry policy against a probe that succeeds late.
func ProbeChargebackTemplate() int {
	policy := retry.DefaultPolicy("chargeback-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeChargebackTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ChargebackTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
