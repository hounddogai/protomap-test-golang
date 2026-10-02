package ledger

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingAccrualPolicyStatus where a pending accrual policy is in its life cycle.
type PendingAccrualPolicyStatus string

const (
	PendingAccrualPolicyStatusProposed  PendingAccrualPolicyStatus = "proposed"
	PendingAccrualPolicyStatusApproved  PendingAccrualPolicyStatus = "approved"
	PendingAccrualPolicyStatusRejected  PendingAccrualPolicyStatus = "rejected"
	PendingAccrualPolicyStatusWithdrawn PendingAccrualPolicyStatus = "withdrawn"
)

// PendingAccrualPolicy is a pending accrual policy. Its code is unique within a tenant.
type PendingAccrualPolicy struct {
	Code     string
	Label    string
	Approved bool
	Tags     []string
	Visible  bool
	Currency string
	Ratio    float64
	Status   PendingAccrualPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingAccrualPolicy) IsTerminal() bool {
	switch p.Status {
	case PendingAccrualPolicyStatusWithdrawn:
		return true
	}
	return false
}

func (p *PendingAccrualPolicy) CanMoveTo(next PendingAccrualPolicyStatus) bool {
	switch p.Status {
	case PendingAccrualPolicyStatusProposed:
		switch next {
		case PendingAccrualPolicyStatusApproved, PendingAccrualPolicyStatusRejected:
			return true
		}
		return false
	case PendingAccrualPolicyStatusApproved:
		return next == PendingAccrualPolicyStatusRejected || next == PendingAccrualPolicyStatusWithdrawn
	case PendingAccrualPolicyStatusRejected:
		return next == PendingAccrualPolicyStatusWithdrawn
	}
	return false
}

func (p *PendingAccrualPolicy) MoveTo(next PendingAccrualPolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending accrual policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingAccrualPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PendingAccrualPolicy) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PendingAccrualPolicy) MeasuredValue() float64 {
	return p.Ratio
}

func (p *PendingAccrualPolicy) Copy() *PendingAccrualPolicy {
	return &PendingAccrualPolicy{
		Code:     p.Code,
		Label:    p.Label,
		Approved: p.Approved,
		Tags:     p.Tags,
		Visible:  p.Visible,
		Currency: p.Currency,
		Ratio:    p.Ratio,
		Status:   p.Status,
	}
}

func (p *PendingAccrualPolicy) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingAccrualPolicy starts a pending accrual policy in status proposed.
func NewPendingAccrualPolicy(code string, label string) *PendingAccrualPolicy {
	return &PendingAccrualPolicy{
		Code:     code,
		Label:    label,
		Approved: false,
		Tags:     []string{},
		Visible:  false,
		Currency: "",
		Ratio:    0.0,
		Status:   PendingAccrualPolicyStatusProposed,
	}
}
