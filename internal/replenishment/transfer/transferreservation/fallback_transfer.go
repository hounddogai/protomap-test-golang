package transferreservation

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackTransferPolicyStatus where a fallback transfer policy is in its life cycle.
type FallbackTransferPolicyStatus string

const (
	FallbackTransferPolicyStatusIdle     FallbackTransferPolicyStatus = "idle"
	FallbackTransferPolicyStatusWarming  FallbackTransferPolicyStatus = "warming"
	FallbackTransferPolicyStatusReady    FallbackTransferPolicyStatus = "ready"
	FallbackTransferPolicyStatusDraining FallbackTransferPolicyStatus = "draining"
	FallbackTransferPolicyStatusStopped  FallbackTransferPolicyStatus = "stopped"
)

// FallbackTransferPolicy is a fallback transfer policy as the transfer team keeps it.
type FallbackTransferPolicy struct {
	Code     string
	Label    string
	Timezone string
	Maximum  float64
	Source   string
	Capacity int
	Currency string
	Status   FallbackTransferPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackTransferPolicy) IsTerminal() bool {
	switch f.Status {
	case FallbackTransferPolicyStatusStopped:
		return true
	}
	return false
}

func (f *FallbackTransferPolicy) CanMoveTo(next FallbackTransferPolicyStatus) bool {
	switch f.Status {
	case FallbackTransferPolicyStatusIdle:
		return next == FallbackTransferPolicyStatusStopped
	case FallbackTransferPolicyStatusWarming:
		switch next {
		case FallbackTransferPolicyStatusReady, FallbackTransferPolicyStatusStopped:
			return true
		}
		return false
	case FallbackTransferPolicyStatusReady:
		switch next {
		case FallbackTransferPolicyStatusStopped:
			return true
		}
		return false
	case FallbackTransferPolicyStatusDraining:
		return next == FallbackTransferPolicyStatusStopped
	}
	return false
}

func (f *FallbackTransferPolicy) MoveTo(next FallbackTransferPolicyStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback transfer policy %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackTransferPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FallbackTransferPolicy) AdjustedLoad() float64 {
	return math.Round((float64(f.Capacity)+f.Maximum)*100) / 100
}

func (f *FallbackTransferPolicy) Copy() *FallbackTransferPolicy {
	return &FallbackTransferPolicy{
		Code:     f.Code,
		Label:    f.Label,
		Timezone: f.Timezone,
		Maximum:  f.Maximum,
		Source:   f.Source,
		Capacity: f.Capacity,
		Currency: f.Currency,
		Status:   f.Status,
	}
}

func (f *FallbackTransferPolicy) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFallbackTransferPolicy starts a fallback transfer policy in status idle.
func NewFallbackTransferPolicy(code string, label string) *FallbackTransferPolicy {
	return &FallbackTransferPolicy{
		Code:     code,
		Label:    label,
		Timezone: "",
		Maximum:  0.0,
		Source:   "",
		Capacity: 0,
		Currency: "",
		Status:   FallbackTransferPolicyStatusIdle,
	}
}
