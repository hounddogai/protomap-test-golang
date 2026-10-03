package variance

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistPolicyStatus where a stylist policy is in its life cycle.
type StylistPolicyStatus string

const (
	StylistPolicyStatusPlanned    StylistPolicyStatus = "planned"
	StylistPolicyStatusScheduled  StylistPolicyStatus = "scheduled"
	StylistPolicyStatusInProgress StylistPolicyStatus = "in_progress"
	StylistPolicyStatusCompleted  StylistPolicyStatus = "completed"
	StylistPolicyStatusCancelled  StylistPolicyStatus = "cancelled"
)

// StylistPolicy is a stylist policy as the stylist team keeps it.
type StylistPolicy struct {
	Code        string
	Name        string
	FloorValue  float64
	Description string
	EndsAt      int
	Region      string
	Maximum     float64
	UnitPrice   float64
	BatchSize   int
	Status      StylistPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistPolicy) IsTerminal() bool {
	switch s.Status {
	case StylistPolicyStatusCancelled:
		return true
	}
	return false
}

func (s *StylistPolicy) CanMoveTo(next StylistPolicyStatus) bool {
	switch s.Status {
	case StylistPolicyStatusPlanned:
		switch next {
		case StylistPolicyStatusScheduled, StylistPolicyStatusCompleted:
			return true
		}
		return false
	case StylistPolicyStatusScheduled:
		switch next {
		case StylistPolicyStatusCompleted, StylistPolicyStatusCancelled:
			return true
		}
		return false
	case StylistPolicyStatusInProgress:
		switch next {
		case StylistPolicyStatusCompleted, StylistPolicyStatusCancelled:
			return true
		}
		return false
	case StylistPolicyStatusCompleted:
		return next == StylistPolicyStatusCancelled
	}
	return false
}

func (s *StylistPolicy) MoveTo(next StylistPolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *StylistPolicy) Label() string {
	return fmt.Sprintf("%v %v", "stylist policy", s.Code)
}

func (s *StylistPolicy) EffectiveExposure() float64 {
	return math.Round((float64(s.EndsAt)-s.FloorValue)*100) / 100
}

func (s *StylistPolicy) Copy() *StylistPolicy {
	return &StylistPolicy{
		Code:        s.Code,
		Name:        s.Name,
		FloorValue:  s.FloorValue,
		Description: s.Description,
		EndsAt:      s.EndsAt,
		Region:      s.Region,
		Maximum:     s.Maximum,
		UnitPrice:   s.UnitPrice,
		BatchSize:   s.BatchSize,
		Status:      s.Status,
	}
}

func (s *StylistPolicy) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewStylistPolicy starts a stylist policy in status planned.
func NewStylistPolicy(code string, name string) *StylistPolicy {
	return &StylistPolicy{
		Code:        code,
		Name:        name,
		FloorValue:  0.0,
		Description: "",
		EndsAt:      0,
		Region:      "",
		Maximum:     0.0,
		UnitPrice:   0.0,
		BatchSize:   0,
		Status:      StylistPolicyStatusPlanned,
	}
}
