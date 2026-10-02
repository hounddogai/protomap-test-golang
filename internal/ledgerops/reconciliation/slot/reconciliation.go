package slot

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationPolicyStatus where a reconciliation policy is in its life cycle.
type ReconciliationPolicyStatus string

const (
	ReconciliationPolicyStatusIdle     ReconciliationPolicyStatus = "idle"
	ReconciliationPolicyStatusWarming  ReconciliationPolicyStatus = "warming"
	ReconciliationPolicyStatusReady    ReconciliationPolicyStatus = "ready"
	ReconciliationPolicyStatusDraining ReconciliationPolicyStatus = "draining"
	ReconciliationPolicyStatusStopped  ReconciliationPolicyStatus = "stopped"
)

// ReconciliationPolicy is a reconciliation policy as the reconciliation team keeps it.
type ReconciliationPolicy struct {
	Code         string
	Label        string
	Channel      string
	Checksum     string
	Minimum      float64
	Title        string
	Summary      string
	Aisle        string
	ContactEmail string
	Status       ReconciliationPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationPolicy) IsTerminal() bool {
	switch r.Status {
	case ReconciliationPolicyStatusStopped:
		return true
	}
	return false
}

func (r *ReconciliationPolicy) CanMoveTo(next ReconciliationPolicyStatus) bool {
	switch r.Status {
	case ReconciliationPolicyStatusIdle:
		switch next {
		case ReconciliationPolicyStatusReady:
			return true
		}
		return false
	case ReconciliationPolicyStatusWarming:
		return next == ReconciliationPolicyStatusStopped
	case ReconciliationPolicyStatusReady:
		return next == ReconciliationPolicyStatusDraining
	case ReconciliationPolicyStatusDraining:
		return next == ReconciliationPolicyStatusStopped
	}
	return false
}

func (r *ReconciliationPolicy) MoveTo(next ReconciliationPolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *ReconciliationPolicy) MeasuredValue() float64 {
	return r.Minimum
}

func (r *ReconciliationPolicy) Copy() *ReconciliationPolicy {
	return &ReconciliationPolicy{
		Code:         r.Code,
		Label:        r.Label,
		Channel:      r.Channel,
		Checksum:     r.Checksum,
		Minimum:      r.Minimum,
		Title:        r.Title,
		Summary:      r.Summary,
		Aisle:        r.Aisle,
		ContactEmail: r.ContactEmail,
		Status:       r.Status,
	}
}

func (r *ReconciliationPolicy) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewReconciliationPolicy starts a reconciliation policy in status idle.
func NewReconciliationPolicy(code string, label string) *ReconciliationPolicy {
	return &ReconciliationPolicy{
		Code:         code,
		Label:        label,
		Channel:      "",
		Checksum:     "",
		Minimum:      0.0,
		Title:        "",
		Summary:      "",
		Aisle:        "",
		ContactEmail: "",
		Status:       ReconciliationPolicyStatusIdle,
	}
}
