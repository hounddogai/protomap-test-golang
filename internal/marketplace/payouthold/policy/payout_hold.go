// Package policy holds the payout hold policy records of marketplace's payout hold work, and the rules,
// stores, and calculations around them.
package policy

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldPolicyStatus where a payout hold policy is in its life cycle.
type PayoutHoldPolicyStatus string

const (
	PayoutHoldPolicyStatusProposed  PayoutHoldPolicyStatus = "proposed"
	PayoutHoldPolicyStatusApproved  PayoutHoldPolicyStatus = "approved"
	PayoutHoldPolicyStatusRejected  PayoutHoldPolicyStatus = "rejected"
	PayoutHoldPolicyStatusWithdrawn PayoutHoldPolicyStatus = "withdrawn"
)

// PayoutHoldPolicy is a payout hold policy as the payout hold team keeps it.
type PayoutHoldPolicy struct {
	Code      string
	Label     string
	Threshold float64
	StoreID   string
	Quantity  int
	ExpiresAt int
	Status    PayoutHoldPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldPolicy) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldPolicyStatusWithdrawn:
		return true
	}
	return false
}

func (p *PayoutHoldPolicy) CanMoveTo(next PayoutHoldPolicyStatus) bool {
	switch p.Status {
	case PayoutHoldPolicyStatusProposed:
		switch next {
		case PayoutHoldPolicyStatusApproved, PayoutHoldPolicyStatusRejected:
			return true
		}
		return false
	case PayoutHoldPolicyStatusApproved:
		switch next {
		case PayoutHoldPolicyStatusRejected:
			return true
		}
		return false
	case PayoutHoldPolicyStatusRejected:
		return next == PayoutHoldPolicyStatusWithdrawn
	}
	return false
}

func (p *PayoutHoldPolicy) MoveTo(next PayoutHoldPolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PayoutHoldPolicy) ProjectedVolume() float64 {
	return math.Round(p.Threshold*float64(p.ExpiresAt)*100) / 100
}

func (p *PayoutHoldPolicy) Copy() *PayoutHoldPolicy {
	return &PayoutHoldPolicy{
		Code:      p.Code,
		Label:     p.Label,
		Threshold: p.Threshold,
		StoreID:   p.StoreID,
		Quantity:  p.Quantity,
		ExpiresAt: p.ExpiresAt,
		Status:    p.Status,
	}
}

func (p *PayoutHoldPolicy) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldPolicy starts a payout hold policy in status proposed.
func NewPayoutHoldPolicy(code string, label string) *PayoutHoldPolicy {
	return &PayoutHoldPolicy{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		StoreID:   "",
		Quantity:  0,
		ExpiresAt: 0,
		Status:    PayoutHoldPolicyStatusProposed,
	}
}
