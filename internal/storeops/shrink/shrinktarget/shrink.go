package shrinktarget

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkPolicyStatus where a shrink policy is in its life cycle.
type ShrinkPolicyStatus string

const (
	ShrinkPolicyStatusIdle     ShrinkPolicyStatus = "idle"
	ShrinkPolicyStatusWarming  ShrinkPolicyStatus = "warming"
	ShrinkPolicyStatusReady    ShrinkPolicyStatus = "ready"
	ShrinkPolicyStatusDraining ShrinkPolicyStatus = "draining"
	ShrinkPolicyStatusStopped  ShrinkPolicyStatus = "stopped"
)

// ShrinkPolicy is a shrink policy as the shrink team keeps it.
type ShrinkPolicy struct {
	Code       string
	Name       string
	Retries    int
	Attempts   int
	MarginRate float64
	Amount     float64
	Rate       float64
	StoreID    string
	Status     ShrinkPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkPolicy) IsTerminal() bool {
	switch s.Status {
	case ShrinkPolicyStatusStopped:
		return true
	}
	return false
}

func (s *ShrinkPolicy) CanMoveTo(next ShrinkPolicyStatus) bool {
	switch s.Status {
	case ShrinkPolicyStatusIdle:
		return next == ShrinkPolicyStatusWarming
	case ShrinkPolicyStatusWarming:
		return next == ShrinkPolicyStatusStopped
	case ShrinkPolicyStatusReady:
		switch next {
		case ShrinkPolicyStatusStopped:
			return true
		}
		return false
	case ShrinkPolicyStatusDraining:
		switch next {
		case ShrinkPolicyStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkPolicy) MoveTo(next ShrinkPolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkPolicy) Label() string {
	return fmt.Sprintf("%v %v", "shrink policy", s.Code)
}

func (s *ShrinkPolicy) AdjustedLoad() float64 {
	return math.Round((float64(s.Attempts)-s.Rate)*100) / 100
}

func (s *ShrinkPolicy) Copy() *ShrinkPolicy {
	return &ShrinkPolicy{
		Code:       s.Code,
		Name:       s.Name,
		Retries:    s.Retries,
		Attempts:   s.Attempts,
		MarginRate: s.MarginRate,
		Amount:     s.Amount,
		Rate:       s.Rate,
		StoreID:    s.StoreID,
		Status:     s.Status,
	}
}

func (s *ShrinkPolicy) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkPolicy starts a shrink policy in status idle.
func NewShrinkPolicy(code string, name string) *ShrinkPolicy {
	return &ShrinkPolicy{
		Code:       code,
		Name:       name,
		Retries:    0,
		Attempts:   0,
		MarginRate: 0.0,
		Amount:     0.0,
		Rate:       0.0,
		StoreID:    "",
		Status:     ShrinkPolicyStatusIdle,
	}
}
