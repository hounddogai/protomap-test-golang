package variance

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentPolicyStatus where a appointment policy is in its life cycle.
type AppointmentPolicyStatus string

const (
	AppointmentPolicyStatusRequested AppointmentPolicyStatus = "requested"
	AppointmentPolicyStatusGranted   AppointmentPolicyStatus = "granted"
	AppointmentPolicyStatusRevoked   AppointmentPolicyStatus = "revoked"
	AppointmentPolicyStatusExpired   AppointmentPolicyStatus = "expired"
)

// AppointmentPolicy is one appointment policy, with what the planners need to act on it.
type AppointmentPolicy struct {
	Code     string
	Name     string
	Cost     float64
	Notes    string
	Active   bool
	Pinned   bool
	Sequence int
	EndsAt   int
	Margin   float64
	Category string
	Summary  string
	Status   AppointmentPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentPolicy) IsTerminal() bool {
	switch a.Status {
	case AppointmentPolicyStatusExpired:
		return true
	}
	return false
}

func (a *AppointmentPolicy) CanMoveTo(next AppointmentPolicyStatus) bool {
	switch a.Status {
	case AppointmentPolicyStatusRequested:
		switch next {
		case AppointmentPolicyStatusExpired:
			return true
		}
		return false
	case AppointmentPolicyStatusGranted:
		return next == AppointmentPolicyStatusRevoked
	case AppointmentPolicyStatusRevoked:
		switch next {
		case AppointmentPolicyStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentPolicy) MoveTo(next AppointmentPolicyStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment policy %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentPolicy) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AppointmentPolicy) AdjustedValue() float64 {
	return math.Round((float64(a.EndsAt)+a.Margin)*100) / 100
}

func (a *AppointmentPolicy) Copy() *AppointmentPolicy {
	return &AppointmentPolicy{
		Code:     a.Code,
		Name:     a.Name,
		Cost:     a.Cost,
		Notes:    a.Notes,
		Active:   a.Active,
		Pinned:   a.Pinned,
		Sequence: a.Sequence,
		EndsAt:   a.EndsAt,
		Margin:   a.Margin,
		Category: a.Category,
		Summary:  a.Summary,
		Status:   a.Status,
	}
}

func (a *AppointmentPolicy) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAppointmentPolicy starts a appointment policy in status requested.
func NewAppointmentPolicy(code string, name string) *AppointmentPolicy {
	return &AppointmentPolicy{
		Code:     code,
		Name:     name,
		Cost:     0.0,
		Notes:    "",
		Active:   false,
		Pinned:   false,
		Sequence: 0,
		EndsAt:   0,
		Margin:   0.0,
		Category: "",
		Summary:  "",
		Status:   AppointmentPolicyStatusRequested,
	}
}
