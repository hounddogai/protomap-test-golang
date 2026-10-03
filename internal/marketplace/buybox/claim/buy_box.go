package claim

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxPolicyStatus where a buy box policy is in its life cycle.
type BuyBoxPolicyStatus string

const (
	BuyBoxPolicyStatusPlanned    BuyBoxPolicyStatus = "planned"
	BuyBoxPolicyStatusScheduled  BuyBoxPolicyStatus = "scheduled"
	BuyBoxPolicyStatusInProgress BuyBoxPolicyStatus = "in_progress"
	BuyBoxPolicyStatusCompleted  BuyBoxPolicyStatus = "completed"
	BuyBoxPolicyStatusCancelled  BuyBoxPolicyStatus = "cancelled"
)

// BuyBoxPolicy is one buy box policy, with what the planners need to act on it.
type BuyBoxPolicy struct {
	Code     string
	Label    string
	Name     string
	Approved bool
	Archived bool
	Amount   float64
	Status   BuyBoxPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxPolicy) IsTerminal() bool {
	switch b.Status {
	case BuyBoxPolicyStatusCancelled:
		return true
	}
	return false
}

func (b *BuyBoxPolicy) CanMoveTo(next BuyBoxPolicyStatus) bool {
	switch b.Status {
	case BuyBoxPolicyStatusPlanned:
		return next == BuyBoxPolicyStatusCancelled
	case BuyBoxPolicyStatusScheduled:
		return next == BuyBoxPolicyStatusCompleted || next == BuyBoxPolicyStatusCancelled
	case BuyBoxPolicyStatusInProgress:
		switch next {
		case BuyBoxPolicyStatusCompleted, BuyBoxPolicyStatusCancelled:
			return true
		}
		return false
	case BuyBoxPolicyStatusCompleted:
		switch next {
		case BuyBoxPolicyStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxPolicy) MoveTo(next BuyBoxPolicyStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box policy %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Label)
}

func (b *BuyBoxPolicy) MeasuredValue() float64 {
	return b.Amount
}

func (b *BuyBoxPolicy) Copy() *BuyBoxPolicy {
	return &BuyBoxPolicy{
		Code:     b.Code,
		Label:    b.Label,
		Name:     b.Name,
		Approved: b.Approved,
		Archived: b.Archived,
		Amount:   b.Amount,
		Status:   b.Status,
	}
}

func (b *BuyBoxPolicy) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBuyBoxPolicy starts a buy box policy in status planned.
func NewBuyBoxPolicy(code string, label string) *BuyBoxPolicy {
	return &BuyBoxPolicy{
		Code:     code,
		Label:    label,
		Name:     "",
		Approved: false,
		Archived: false,
		Amount:   0.0,
		Status:   BuyBoxPolicyStatusPlanned,
	}
}
