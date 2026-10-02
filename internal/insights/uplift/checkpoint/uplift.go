package checkpoint

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftPolicyStatus where a uplift policy is in its life cycle.
type UpliftPolicyStatus string

const (
	UpliftPolicyStatusNew     UpliftPolicyStatus = "new"
	UpliftPolicyStatusQueued  UpliftPolicyStatus = "queued"
	UpliftPolicyStatusRunning UpliftPolicyStatus = "running"
	UpliftPolicyStatusDone    UpliftPolicyStatus = "done"
	UpliftPolicyStatusFailed  UpliftPolicyStatus = "failed"
)

// UpliftPolicy is the record of a uplift policy and its current status.
type UpliftPolicy struct {
	Code     string
	Label    string
	Tags     []string
	Attempts int
	Amount   float64
	Status   UpliftPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftPolicy) IsTerminal() bool {
	switch u.Status {
	case UpliftPolicyStatusFailed:
		return true
	}
	return false
}

func (u *UpliftPolicy) CanMoveTo(next UpliftPolicyStatus) bool {
	switch u.Status {
	case UpliftPolicyStatusNew:
		switch next {
		case UpliftPolicyStatusFailed:
			return true
		}
		return false
	case UpliftPolicyStatusQueued:
		return next == UpliftPolicyStatusRunning || next == UpliftPolicyStatusDone
	case UpliftPolicyStatusRunning:
		switch next {
		case UpliftPolicyStatusFailed:
			return true
		}
		return false
	case UpliftPolicyStatusDone:
		switch next {
		case UpliftPolicyStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftPolicy) MoveTo(next UpliftPolicyStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift policy %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "uplift policy", u.Code)
}

func (u *UpliftPolicy) HasTag(tag string) bool {
	for _, candidate := range u.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (u *UpliftPolicy) NetVolume() float64 {
	return math.Round((float64(u.Attempts)+u.Amount)*100) / 100
}

func (u *UpliftPolicy) Copy() *UpliftPolicy {
	return &UpliftPolicy{
		Code:     u.Code,
		Label:    u.Label,
		Tags:     u.Tags,
		Attempts: u.Attempts,
		Amount:   u.Amount,
		Status:   u.Status,
	}
}

func (u *UpliftPolicy) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftPolicy starts a uplift policy in status new.
func NewUpliftPolicy(code string, label string) *UpliftPolicy {
	return &UpliftPolicy{
		Code:     code,
		Label:    label,
		Tags:     []string{},
		Attempts: 0,
		Amount:   0.0,
		Status:   UpliftPolicyStatusNew,
	}
}
