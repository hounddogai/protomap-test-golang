package baseline

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualRebatePolicyStatus where a manual rebate policy is in its life cycle.
type ManualRebatePolicyStatus string

const (
	ManualRebatePolicyStatusRequested ManualRebatePolicyStatus = "requested"
	ManualRebatePolicyStatusGranted   ManualRebatePolicyStatus = "granted"
	ManualRebatePolicyStatusRevoked   ManualRebatePolicyStatus = "revoked"
	ManualRebatePolicyStatusExpired   ManualRebatePolicyStatus = "expired"
)

// ManualRebatePolicy is the record of a manual rebate policy and its current status.
type ManualRebatePolicy struct {
	Code       string
	Title      string
	Label      string
	OwnerID    string
	Retries    int
	FloorValue float64
	Active     bool
	Status     ManualRebatePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualRebatePolicy) IsTerminal() bool {
	switch m.Status {
	case ManualRebatePolicyStatusExpired:
		return true
	}
	return false
}

func (m *ManualRebatePolicy) CanMoveTo(next ManualRebatePolicyStatus) bool {
	switch m.Status {
	case ManualRebatePolicyStatusRequested:
		return next == ManualRebatePolicyStatusGranted || next == ManualRebatePolicyStatusExpired
	case ManualRebatePolicyStatusGranted:
		return next == ManualRebatePolicyStatusRevoked
	case ManualRebatePolicyStatusRevoked:
		switch next {
		case ManualRebatePolicyStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualRebatePolicy) MoveTo(next ManualRebatePolicyStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual rebate policy %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualRebatePolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual rebate policy", m.Code)
}

func (m *ManualRebatePolicy) AdjustedValue() float64 {
	return math.Round((m.FloorValue-float64(m.Retries))*100) / 100
}

func (m *ManualRebatePolicy) Copy() *ManualRebatePolicy {
	return &ManualRebatePolicy{
		Code:       m.Code,
		Title:      m.Title,
		Label:      m.Label,
		OwnerID:    m.OwnerID,
		Retries:    m.Retries,
		FloorValue: m.FloorValue,
		Active:     m.Active,
		Status:     m.Status,
	}
}

func (m *ManualRebatePolicy) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewManualRebatePolicy starts a manual rebate policy in status requested.
func NewManualRebatePolicy(code string, title string) *ManualRebatePolicy {
	return &ManualRebatePolicy{
		Code:       code,
		Title:      title,
		Label:      "",
		OwnerID:    "",
		Retries:    0,
		FloorValue: 0.0,
		Active:     false,
		Status:     ManualRebatePolicyStatusRequested,
	}
}
