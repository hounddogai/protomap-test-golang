// Package policy holds the scheduled uplift policy records of insights's uplift work, and the rules, stores,
// and calculations around them.
package policy

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledUpliftPolicyStatus where a scheduled uplift policy is in its life cycle.
type ScheduledUpliftPolicyStatus string

const (
	ScheduledUpliftPolicyStatusOpen     ScheduledUpliftPolicyStatus = "open"
	ScheduledUpliftPolicyStatusInReview ScheduledUpliftPolicyStatus = "in_review"
	ScheduledUpliftPolicyStatusResolved ScheduledUpliftPolicyStatus = "resolved"
	ScheduledUpliftPolicyStatusReopened ScheduledUpliftPolicyStatus = "reopened"
	ScheduledUpliftPolicyStatusArchived ScheduledUpliftPolicyStatus = "archived"
)

// ScheduledUpliftPolicy is one scheduled uplift policy, with what the planners need to act on it.
type ScheduledUpliftPolicy struct {
	Code       string
	Label      string
	BasketSize int
	GraceDays  int
	FloorValue float64
	Timezone   string
	Checksum   string
	UpdatedAt  int
	Status     ScheduledUpliftPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledUpliftPolicy) IsTerminal() bool {
	switch s.Status {
	case ScheduledUpliftPolicyStatusArchived:
		return true
	}
	return false
}

func (s *ScheduledUpliftPolicy) CanMoveTo(next ScheduledUpliftPolicyStatus) bool {
	switch s.Status {
	case ScheduledUpliftPolicyStatusOpen:
		return next == ScheduledUpliftPolicyStatusArchived
	case ScheduledUpliftPolicyStatusInReview:
		switch next {
		case ScheduledUpliftPolicyStatusArchived:
			return true
		}
		return false
	case ScheduledUpliftPolicyStatusResolved:
		return next == ScheduledUpliftPolicyStatusArchived
	case ScheduledUpliftPolicyStatusReopened:
		switch next {
		case ScheduledUpliftPolicyStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledUpliftPolicy) MoveTo(next ScheduledUpliftPolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled uplift policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledUpliftPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scheduled uplift policy", s.Code)
}

func (s *ScheduledUpliftPolicy) NetVolume() float64 {
	return math.Round((float64(s.UpdatedAt)-float64(s.BasketSize))*100) / 100
}

func (s *ScheduledUpliftPolicy) Copy() *ScheduledUpliftPolicy {
	return &ScheduledUpliftPolicy{
		Code:       s.Code,
		Label:      s.Label,
		BasketSize: s.BasketSize,
		GraceDays:  s.GraceDays,
		FloorValue: s.FloorValue,
		Timezone:   s.Timezone,
		Checksum:   s.Checksum,
		UpdatedAt:  s.UpdatedAt,
		Status:     s.Status,
	}
}

func (s *ScheduledUpliftPolicy) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledUpliftPolicy starts a scheduled uplift policy in status open.
func NewScheduledUpliftPolicy(code string, label string) *ScheduledUpliftPolicy {
	return &ScheduledUpliftPolicy{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		GraceDays:  0,
		FloorValue: 0.0,
		Timezone:   "",
		Checksum:   "",
		UpdatedAt:  0,
		Status:     ScheduledUpliftPolicyStatusOpen,
	}
}
