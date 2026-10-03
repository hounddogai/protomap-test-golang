package reservation

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferPolicyStatus where a transfer policy is in its life cycle.
type TransferPolicyStatus string

const (
	TransferPolicyStatusIdle     TransferPolicyStatus = "idle"
	TransferPolicyStatusWarming  TransferPolicyStatus = "warming"
	TransferPolicyStatusReady    TransferPolicyStatus = "ready"
	TransferPolicyStatusDraining TransferPolicyStatus = "draining"
	TransferPolicyStatusStopped  TransferPolicyStatus = "stopped"
)

// TransferPolicy is the record of a transfer policy and its current status.
type TransferPolicy struct {
	Code        string
	Title       string
	PromoCode   string
	TaxCode     string
	Priority    int
	Capacity    int
	Segment     string
	Description string
	Status      TransferPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tp *TransferPolicy) IsTerminal() bool {
	switch tp.Status {
	case TransferPolicyStatusStopped:
		return true
	}
	return false
}

func (tp *TransferPolicy) CanMoveTo(next TransferPolicyStatus) bool {
	switch tp.Status {
	case TransferPolicyStatusIdle:
		return next == TransferPolicyStatusReady || next == TransferPolicyStatusDraining
	case TransferPolicyStatusWarming:
		return next == TransferPolicyStatusDraining
	case TransferPolicyStatusReady:
		switch next {
		case TransferPolicyStatusDraining, TransferPolicyStatusStopped:
			return true
		}
		return false
	case TransferPolicyStatusDraining:
		switch next {
		case TransferPolicyStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (tp *TransferPolicy) MoveTo(next TransferPolicyStatus) error {
	if !tp.CanMoveTo(next) {
		return fmt.Errorf("transfer policy %v cannot move from %v to %v", tp.Code, tp.Status, next)
	}
	tp.Status = next
	return nil
}

func (tp *TransferPolicy) Label() string {
	return fmt.Sprintf("%v (%v)", tp.Code, tp.Title)
}

func (tp *TransferPolicy) EffectiveExposure() float64 {
	return math.Round(float64(tp.Capacity)*float64(tp.Priority)*100) / 100
}

func (tp *TransferPolicy) Copy() *TransferPolicy {
	return &TransferPolicy{
		Code:        tp.Code,
		Title:       tp.Title,
		PromoCode:   tp.PromoCode,
		TaxCode:     tp.TaxCode,
		Priority:    tp.Priority,
		Capacity:    tp.Capacity,
		Segment:     tp.Segment,
		Description: tp.Description,
		Status:      tp.Status,
	}
}

func (tp *TransferPolicy) GroupKey() string {
	return text.Normalize(tp.Segment)
}

// NewTransferPolicy starts a transfer policy in status idle.
func NewTransferPolicy(code string, title string) *TransferPolicy {
	return &TransferPolicy{
		Code:        code,
		Title:       title,
		PromoCode:   "",
		TaxCode:     "",
		Priority:    0,
		Capacity:    0,
		Segment:     "",
		Description: "",
		Status:      TransferPolicyStatusIdle,
	}
}
