// Package policy holds the scorecard policy records of vendorhub's scorecard work, and the rules, stores, and
// calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardPolicyStatus where a scorecard policy is in its life cycle.
type ScorecardPolicyStatus string

const (
	ScorecardPolicyStatusIdle     ScorecardPolicyStatus = "idle"
	ScorecardPolicyStatusWarming  ScorecardPolicyStatus = "warming"
	ScorecardPolicyStatusReady    ScorecardPolicyStatus = "ready"
	ScorecardPolicyStatusDraining ScorecardPolicyStatus = "draining"
	ScorecardPolicyStatusStopped  ScorecardPolicyStatus = "stopped"
)

// ScorecardPolicy is a scorecard policy. Its code is unique within a tenant.
type ScorecardPolicy struct {
	Code            string
	Label           string
	Discount        float64
	DurationMinutes int
	BasketSize      int
	Status          ScorecardPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardPolicy) IsTerminal() bool {
	switch s.Status {
	case ScorecardPolicyStatusStopped:
		return true
	}
	return false
}

func (s *ScorecardPolicy) CanMoveTo(next ScorecardPolicyStatus) bool {
	switch s.Status {
	case ScorecardPolicyStatusIdle:
		switch next {
		case ScorecardPolicyStatusStopped:
			return true
		}
		return false
	case ScorecardPolicyStatusWarming:
		return next == ScorecardPolicyStatusReady
	case ScorecardPolicyStatusReady:
		return next == ScorecardPolicyStatusDraining || next == ScorecardPolicyStatusStopped
	case ScorecardPolicyStatusDraining:
		return next == ScorecardPolicyStatusStopped
	}
	return false
}

func (s *ScorecardPolicy) MoveTo(next ScorecardPolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard policy", s.Code)
}

func (s *ScorecardPolicy) ProjectedExposure() float64 {
	return math.Round((float64(s.BasketSize)-float64(s.DurationMinutes))*100) / 100
}

func (s *ScorecardPolicy) Copy() *ScorecardPolicy {
	return &ScorecardPolicy{
		Code:            s.Code,
		Label:           s.Label,
		Discount:        s.Discount,
		DurationMinutes: s.DurationMinutes,
		BasketSize:      s.BasketSize,
		Status:          s.Status,
	}
}

func (s *ScorecardPolicy) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardPolicy starts a scorecard policy in status idle.
func NewScorecardPolicy(code string, label string) *ScorecardPolicy {
	return &ScorecardPolicy{
		Code:            code,
		Label:           label,
		Discount:        0.0,
		DurationMinutes: 0,
		BasketSize:      0,
		Status:          ScorecardPolicyStatusIdle,
	}
}
