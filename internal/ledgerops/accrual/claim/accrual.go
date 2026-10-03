package claim

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualPolicyStatus where a accrual policy is in its life cycle.
type AccrualPolicyStatus string

const (
	AccrualPolicyStatusDraft     AccrualPolicyStatus = "draft"
	AccrualPolicyStatusPending   AccrualPolicyStatus = "pending"
	AccrualPolicyStatusActive    AccrualPolicyStatus = "active"
	AccrualPolicyStatusSuspended AccrualPolicyStatus = "suspended"
	AccrualPolicyStatusClosed    AccrualPolicyStatus = "closed"
)

// AccrualPolicy is a accrual policy. Its code is unique within a tenant.
type AccrualPolicy struct {
	Code      string
	Title     string
	Brand     string
	BatchSize int
	Unit      string
	Label     string
	Maximum   float64
	Rate      float64
	StoreID   string
	Sequence  int
	Category  string
	Status    AccrualPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualPolicy) IsTerminal() bool {
	switch a.Status {
	case AccrualPolicyStatusClosed:
		return true
	}
	return false
}

func (a *AccrualPolicy) CanMoveTo(next AccrualPolicyStatus) bool {
	switch a.Status {
	case AccrualPolicyStatusDraft:
		switch next {
		case AccrualPolicyStatusActive, AccrualPolicyStatusSuspended:
			return true
		}
		return false
	case AccrualPolicyStatusPending:
		switch next {
		case AccrualPolicyStatusSuspended, AccrualPolicyStatusClosed:
			return true
		}
		return false
	case AccrualPolicyStatusActive:
		return next == AccrualPolicyStatusSuspended || next == AccrualPolicyStatusClosed
	case AccrualPolicyStatusSuspended:
		return next == AccrualPolicyStatusClosed
	}
	return false
}

func (a *AccrualPolicy) MoveTo(next AccrualPolicyStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual policy %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual policy", a.Code)
}

func (a *AccrualPolicy) EffectiveValue() float64 {
	return math.Round((a.Rate-float64(a.Sequence))*100) / 100
}

func (a *AccrualPolicy) Copy() *AccrualPolicy {
	return &AccrualPolicy{
		Code:      a.Code,
		Title:     a.Title,
		Brand:     a.Brand,
		BatchSize: a.BatchSize,
		Unit:      a.Unit,
		Label:     a.Label,
		Maximum:   a.Maximum,
		Rate:      a.Rate,
		StoreID:   a.StoreID,
		Sequence:  a.Sequence,
		Category:  a.Category,
		Status:    a.Status,
	}
}

func (a *AccrualPolicy) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAccrualPolicy starts a accrual policy in status draft.
func NewAccrualPolicy(code string, title string) *AccrualPolicy {
	return &AccrualPolicy{
		Code:      code,
		Title:     title,
		Brand:     "",
		BatchSize: 0,
		Unit:      "",
		Label:     "",
		Maximum:   0.0,
		Rate:      0.0,
		StoreID:   "",
		Sequence:  0,
		Category:  "",
		Status:    AccrualPolicyStatusDraft,
	}
}
