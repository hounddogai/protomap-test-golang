package manifest

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionPolicyStatus where a attribution policy is in its life cycle.
type AttributionPolicyStatus string

const (
	AttributionPolicyStatusDraft     AttributionPolicyStatus = "draft"
	AttributionPolicyStatusPending   AttributionPolicyStatus = "pending"
	AttributionPolicyStatusActive    AttributionPolicyStatus = "active"
	AttributionPolicyStatusSuspended AttributionPolicyStatus = "suspended"
	AttributionPolicyStatusClosed    AttributionPolicyStatus = "closed"
)

// AttributionPolicy is a attribution policy as the attribution team keeps it.
type AttributionPolicy struct {
	Code       string
	Label      string
	Quantity   int
	FloorValue float64
	GraceDays  int
	Minimum    float64
	Source     string
	Status     AttributionPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionPolicy) IsTerminal() bool {
	switch a.Status {
	case AttributionPolicyStatusClosed:
		return true
	}
	return false
}

func (a *AttributionPolicy) CanMoveTo(next AttributionPolicyStatus) bool {
	switch a.Status {
	case AttributionPolicyStatusDraft:
		return next == AttributionPolicyStatusActive || next == AttributionPolicyStatusClosed
	case AttributionPolicyStatusPending:
		switch next {
		case AttributionPolicyStatusSuspended:
			return true
		}
		return false
	case AttributionPolicyStatusActive:
		return next == AttributionPolicyStatusSuspended
	case AttributionPolicyStatusSuspended:
		return next == AttributionPolicyStatusClosed
	}
	return false
}

func (a *AttributionPolicy) MoveTo(next AttributionPolicyStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution policy %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AttributionPolicy) EffectiveExposure() float64 {
	return math.Round((float64(a.GraceDays)-a.FloorValue)*100) / 100
}

func (a *AttributionPolicy) Copy() *AttributionPolicy {
	return &AttributionPolicy{
		Code:       a.Code,
		Label:      a.Label,
		Quantity:   a.Quantity,
		FloorValue: a.FloorValue,
		GraceDays:  a.GraceDays,
		Minimum:    a.Minimum,
		Source:     a.Source,
		Status:     a.Status,
	}
}

func (a *AttributionPolicy) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAttributionPolicy starts a attribution policy in status draft.
func NewAttributionPolicy(code string, label string) *AttributionPolicy {
	return &AttributionPolicy{
		Code:       code,
		Label:      label,
		Quantity:   0,
		FloorValue: 0.0,
		GraceDays:  0,
		Minimum:    0.0,
		Source:     "",
		Status:     AttributionPolicyStatusDraft,
	}
}
