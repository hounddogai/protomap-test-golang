package slot

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledShipFromStorePolicyStatus where a scheduled ship from store policy is in its life cycle.
type ScheduledShipFromStorePolicyStatus string

const (
	ScheduledShipFromStorePolicyStatusCreated   ScheduledShipFromStorePolicyStatus = "created"
	ScheduledShipFromStorePolicyStatusValidated ScheduledShipFromStorePolicyStatus = "validated"
	ScheduledShipFromStorePolicyStatusPublished ScheduledShipFromStorePolicyStatus = "published"
	ScheduledShipFromStorePolicyStatusRetired   ScheduledShipFromStorePolicyStatus = "retired"
)

// ScheduledShipFromStorePolicy is a scheduled ship from store policy as the ship from store team keeps it.
type ScheduledShipFromStorePolicy struct {
	Code         string
	Name         string
	Attempts     int
	ContactEmail string
	Description  string
	ExternalRef  string
	Status       ScheduledShipFromStorePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledShipFromStorePolicy) IsTerminal() bool {
	switch s.Status {
	case ScheduledShipFromStorePolicyStatusRetired:
		return true
	}
	return false
}

func (s *ScheduledShipFromStorePolicy) CanMoveTo(next ScheduledShipFromStorePolicyStatus) bool {
	switch s.Status {
	case ScheduledShipFromStorePolicyStatusCreated:
		return next == ScheduledShipFromStorePolicyStatusRetired
	case ScheduledShipFromStorePolicyStatusValidated:
		switch next {
		case ScheduledShipFromStorePolicyStatusPublished:
			return true
		}
		return false
	case ScheduledShipFromStorePolicyStatusPublished:
		switch next {
		case ScheduledShipFromStorePolicyStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledShipFromStorePolicy) MoveTo(next ScheduledShipFromStorePolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled ship from store policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledShipFromStorePolicy) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScheduledShipFromStorePolicy) MeasuredValue() float64 {
	return float64(s.Attempts)
}

func (s *ScheduledShipFromStorePolicy) Copy() *ScheduledShipFromStorePolicy {
	return &ScheduledShipFromStorePolicy{
		Code:         s.Code,
		Name:         s.Name,
		Attempts:     s.Attempts,
		ContactEmail: s.ContactEmail,
		Description:  s.Description,
		ExternalRef:  s.ExternalRef,
		Status:       s.Status,
	}
}

func (s *ScheduledShipFromStorePolicy) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledShipFromStorePolicy starts a scheduled ship from store policy in status created.
func NewScheduledShipFromStorePolicy(code string, name string) *ScheduledShipFromStorePolicy {
	return &ScheduledShipFromStorePolicy{
		Code:         code,
		Name:         name,
		Attempts:     0,
		ContactEmail: "",
		Description:  "",
		ExternalRef:  "",
		Status:       ScheduledShipFromStorePolicyStatusCreated,
	}
}
