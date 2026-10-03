package target

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackPolicyStatus where a chargeback policy is in its life cycle.
type ChargebackPolicyStatus string

const (
	ChargebackPolicyStatusPlanned    ChargebackPolicyStatus = "planned"
	ChargebackPolicyStatusScheduled  ChargebackPolicyStatus = "scheduled"
	ChargebackPolicyStatusInProgress ChargebackPolicyStatus = "in_progress"
	ChargebackPolicyStatusCompleted  ChargebackPolicyStatus = "completed"
	ChargebackPolicyStatusCancelled  ChargebackPolicyStatus = "cancelled"
)

// ChargebackPolicy is a chargeback policy. Its code is unique within a tenant.
type ChargebackPolicy struct {
	Code       string
	Title      string
	MarginRate float64
	Summary    string
	BatchSize  int
	PackSize   int
	Approved   bool
	Ceiling    float64
	Status     ChargebackPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackPolicy) IsTerminal() bool {
	switch c.Status {
	case ChargebackPolicyStatusCancelled:
		return true
	}
	return false
}

func (c *ChargebackPolicy) CanMoveTo(next ChargebackPolicyStatus) bool {
	switch c.Status {
	case ChargebackPolicyStatusPlanned:
		switch next {
		case ChargebackPolicyStatusInProgress, ChargebackPolicyStatusCompleted:
			return true
		}
		return false
	case ChargebackPolicyStatusScheduled:
		return next == ChargebackPolicyStatusInProgress
	case ChargebackPolicyStatusInProgress:
		return next == ChargebackPolicyStatusCompleted || next == ChargebackPolicyStatusCancelled
	case ChargebackPolicyStatusCompleted:
		switch next {
		case ChargebackPolicyStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackPolicy) MoveTo(next ChargebackPolicyStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback policy %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackPolicy) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ChargebackPolicy) NetExposure() float64 {
	return math.Round(float64(c.PackSize)*float64(c.BatchSize)*100) / 100
}

func (c *ChargebackPolicy) Copy() *ChargebackPolicy {
	return &ChargebackPolicy{
		Code:       c.Code,
		Title:      c.Title,
		MarginRate: c.MarginRate,
		Summary:    c.Summary,
		BatchSize:  c.BatchSize,
		PackSize:   c.PackSize,
		Approved:   c.Approved,
		Ceiling:    c.Ceiling,
		Status:     c.Status,
	}
}

func (c *ChargebackPolicy) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackPolicy starts a chargeback policy in status planned.
func NewChargebackPolicy(code string, title string) *ChargebackPolicy {
	return &ChargebackPolicy{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		Summary:    "",
		BatchSize:  0,
		PackSize:   0,
		Approved:   false,
		Ceiling:    0.0,
		Status:     ChargebackPolicyStatusPlanned,
	}
}
