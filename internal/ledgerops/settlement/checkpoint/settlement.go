package checkpoint

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementPolicyStatus where a settlement policy is in its life cycle.
type SettlementPolicyStatus string

const (
	SettlementPolicyStatusDraft     SettlementPolicyStatus = "draft"
	SettlementPolicyStatusPending   SettlementPolicyStatus = "pending"
	SettlementPolicyStatusActive    SettlementPolicyStatus = "active"
	SettlementPolicyStatusSuspended SettlementPolicyStatus = "suspended"
	SettlementPolicyStatusClosed    SettlementPolicyStatus = "closed"
)

// SettlementPolicy is one settlement policy, with what the planners need to act on it.
type SettlementPolicy struct {
	Code         string
	Title        string
	Summary      string
	Visible      bool
	Threshold    float64
	DiscountRate float64
	Status       SettlementPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementPolicy) IsTerminal() bool {
	switch s.Status {
	case SettlementPolicyStatusClosed:
		return true
	}
	return false
}

func (s *SettlementPolicy) CanMoveTo(next SettlementPolicyStatus) bool {
	switch s.Status {
	case SettlementPolicyStatusDraft:
		switch next {
		case SettlementPolicyStatusPending, SettlementPolicyStatusActive:
			return true
		}
		return false
	case SettlementPolicyStatusPending:
		return next == SettlementPolicyStatusSuspended || next == SettlementPolicyStatusClosed
	case SettlementPolicyStatusActive:
		switch next {
		case SettlementPolicyStatusSuspended:
			return true
		}
		return false
	case SettlementPolicyStatusSuspended:
		switch next {
		case SettlementPolicyStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementPolicy) MoveTo(next SettlementPolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementPolicy) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *SettlementPolicy) ProjectedExposure() float64 {
	return math.Round((s.Threshold-s.DiscountRate)*100) / 100
}

func (s *SettlementPolicy) Copy() *SettlementPolicy {
	return &SettlementPolicy{
		Code:         s.Code,
		Title:        s.Title,
		Summary:      s.Summary,
		Visible:      s.Visible,
		Threshold:    s.Threshold,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *SettlementPolicy) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementPolicy starts a settlement policy in status draft.
func NewSettlementPolicy(code string, title string) *SettlementPolicy {
	return &SettlementPolicy{
		Code:         code,
		Title:        title,
		Summary:      "",
		Visible:      false,
		Threshold:    0.0,
		DiscountRate: 0.0,
		Status:       SettlementPolicyStatusDraft,
	}
}
