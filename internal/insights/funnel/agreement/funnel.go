package agreement

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelPolicyStatus where a funnel policy is in its life cycle.
type FunnelPolicyStatus string

const (
	FunnelPolicyStatusNew     FunnelPolicyStatus = "new"
	FunnelPolicyStatusQueued  FunnelPolicyStatus = "queued"
	FunnelPolicyStatusRunning FunnelPolicyStatus = "running"
	FunnelPolicyStatusDone    FunnelPolicyStatus = "done"
	FunnelPolicyStatusFailed  FunnelPolicyStatus = "failed"
)

// FunnelPolicy is a funnel policy. Its code is unique within a tenant.
type FunnelPolicy struct {
	Code       string
	Label      string
	BasketSize int
	Phone      string
	Sequence   int
	Version    int
	Status     FunnelPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelPolicy) IsTerminal() bool {
	switch f.Status {
	case FunnelPolicyStatusFailed:
		return true
	}
	return false
}

func (f *FunnelPolicy) CanMoveTo(next FunnelPolicyStatus) bool {
	switch f.Status {
	case FunnelPolicyStatusNew:
		switch next {
		case FunnelPolicyStatusDone:
			return true
		}
		return false
	case FunnelPolicyStatusQueued:
		return next == FunnelPolicyStatusRunning
	case FunnelPolicyStatusRunning:
		return next == FunnelPolicyStatusDone || next == FunnelPolicyStatusFailed
	case FunnelPolicyStatusDone:
		return next == FunnelPolicyStatusFailed
	}
	return false
}

func (f *FunnelPolicy) MoveTo(next FunnelPolicyStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel policy %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FunnelPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FunnelPolicy) AdjustedValue() float64 {
	return math.Round(float64(f.Version)*float64(f.BasketSize)*100) / 100
}

func (f *FunnelPolicy) Copy() *FunnelPolicy {
	return &FunnelPolicy{
		Code:       f.Code,
		Label:      f.Label,
		BasketSize: f.BasketSize,
		Phone:      f.Phone,
		Sequence:   f.Sequence,
		Version:    f.Version,
		Status:     f.Status,
	}
}

func (f *FunnelPolicy) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelPolicy starts a funnel policy in status new.
func NewFunnelPolicy(code string, label string) *FunnelPolicy {
	return &FunnelPolicy{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Phone:      "",
		Sequence:   0,
		Version:    0,
		Status:     FunnelPolicyStatusNew,
	}
}
