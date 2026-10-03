package estimate

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockPolicyStatus where a safety stock policy is in its life cycle.
type SafetyStockPolicyStatus string

const (
	SafetyStockPolicyStatusOpen     SafetyStockPolicyStatus = "open"
	SafetyStockPolicyStatusInReview SafetyStockPolicyStatus = "in_review"
	SafetyStockPolicyStatusResolved SafetyStockPolicyStatus = "resolved"
	SafetyStockPolicyStatusReopened SafetyStockPolicyStatus = "reopened"
	SafetyStockPolicyStatusArchived SafetyStockPolicyStatus = "archived"
)

// SafetyStockPolicy is a safety stock policy as the safety stock team keeps it.
type SafetyStockPolicy struct {
	Code            string
	Label           string
	Timezone        string
	Discount        float64
	Summary         string
	Retries         int
	Aisle           string
	DurationMinutes int
	Status          SafetyStockPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockPolicy) IsTerminal() bool {
	switch s.Status {
	case SafetyStockPolicyStatusArchived:
		return true
	}
	return false
}

func (s *SafetyStockPolicy) CanMoveTo(next SafetyStockPolicyStatus) bool {
	switch s.Status {
	case SafetyStockPolicyStatusOpen:
		return next == SafetyStockPolicyStatusInReview || next == SafetyStockPolicyStatusArchived
	case SafetyStockPolicyStatusInReview:
		switch next {
		case SafetyStockPolicyStatusArchived:
			return true
		}
		return false
	case SafetyStockPolicyStatusResolved:
		return next == SafetyStockPolicyStatusReopened || next == SafetyStockPolicyStatusArchived
	case SafetyStockPolicyStatusReopened:
		return next == SafetyStockPolicyStatusArchived
	}
	return false
}

func (s *SafetyStockPolicy) MoveTo(next SafetyStockPolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SafetyStockPolicy) NetLoad() float64 {
	return math.Round((float64(s.DurationMinutes)-float64(s.Retries))*100) / 100
}

func (s *SafetyStockPolicy) Copy() *SafetyStockPolicy {
	return &SafetyStockPolicy{
		Code:            s.Code,
		Label:           s.Label,
		Timezone:        s.Timezone,
		Discount:        s.Discount,
		Summary:         s.Summary,
		Retries:         s.Retries,
		Aisle:           s.Aisle,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *SafetyStockPolicy) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSafetyStockPolicy starts a safety stock policy in status open.
func NewSafetyStockPolicy(code string, label string) *SafetyStockPolicy {
	return &SafetyStockPolicy{
		Code:            code,
		Label:           label,
		Timezone:        "",
		Discount:        0.0,
		Summary:         "",
		Retries:         0,
		Aisle:           "",
		DurationMinutes: 0,
		Status:          SafetyStockPolicyStatusOpen,
	}
}
