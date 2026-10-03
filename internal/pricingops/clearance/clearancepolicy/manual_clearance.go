// Package clearancepolicy holds the manual clearance policy records of pricingops's clearance work, and the
// rules, stores, and calculations around them.
package clearancepolicy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualClearancePolicyStatus where a manual clearance policy is in its life cycle.
type ManualClearancePolicyStatus string

const (
	ManualClearancePolicyStatusRequested ManualClearancePolicyStatus = "requested"
	ManualClearancePolicyStatusGranted   ManualClearancePolicyStatus = "granted"
	ManualClearancePolicyStatusRevoked   ManualClearancePolicyStatus = "revoked"
	ManualClearancePolicyStatusExpired   ManualClearancePolicyStatus = "expired"
)

// ManualClearancePolicy is a manual clearance policy as the clearance team keeps it.
type ManualClearancePolicy struct {
	Code     string
	Title    string
	Limit    int
	Margin   float64
	Quantity int
	Capacity int
	Status   ManualClearancePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualClearancePolicy) IsTerminal() bool {
	switch m.Status {
	case ManualClearancePolicyStatusExpired:
		return true
	}
	return false
}

func (m *ManualClearancePolicy) CanMoveTo(next ManualClearancePolicyStatus) bool {
	switch m.Status {
	case ManualClearancePolicyStatusRequested:
		return next == ManualClearancePolicyStatusGranted || next == ManualClearancePolicyStatusExpired
	case ManualClearancePolicyStatusGranted:
		switch next {
		case ManualClearancePolicyStatusExpired:
			return true
		}
		return false
	case ManualClearancePolicyStatusRevoked:
		return next == ManualClearancePolicyStatusExpired
	}
	return false
}

func (m *ManualClearancePolicy) MoveTo(next ManualClearancePolicyStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual clearance policy %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualClearancePolicy) Label() string {
	return fmt.Sprintf("%v %v", "manual clearance policy", m.Code)
}

func (m *ManualClearancePolicy) EffectiveLoad() float64 {
	return math.Round(float64(m.Limit)*float64(m.Quantity)*100) / 100
}

func (m *ManualClearancePolicy) Copy() *ManualClearancePolicy {
	return &ManualClearancePolicy{
		Code:     m.Code,
		Title:    m.Title,
		Limit:    m.Limit,
		Margin:   m.Margin,
		Quantity: m.Quantity,
		Capacity: m.Capacity,
		Status:   m.Status,
	}
}

func (m *ManualClearancePolicy) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewManualClearancePolicy starts a manual clearance policy in status requested.
func NewManualClearancePolicy(code string, title string) *ManualClearancePolicy {
	return &ManualClearancePolicy{
		Code:     code,
		Title:    title,
		Limit:    0,
		Margin:   0.0,
		Quantity: 0,
		Capacity: 0,
		Status:   ManualClearancePolicyStatusRequested,
	}
}
