package storeallocation

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStorePolicyStatus where a ship from store policy is in its life cycle.
type ShipFromStorePolicyStatus string

const (
	ShipFromStorePolicyStatusNew     ShipFromStorePolicyStatus = "new"
	ShipFromStorePolicyStatusQueued  ShipFromStorePolicyStatus = "queued"
	ShipFromStorePolicyStatusRunning ShipFromStorePolicyStatus = "running"
	ShipFromStorePolicyStatusDone    ShipFromStorePolicyStatus = "done"
	ShipFromStorePolicyStatusFailed  ShipFromStorePolicyStatus = "failed"
)

// ShipFromStorePolicy is one ship from store policy, with what the planners need to act on it.
type ShipFromStorePolicy struct {
	Code       string
	Title      string
	FloorValue float64
	Region     string
	Revision   int
	Unit       string
	Status     ShipFromStorePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStorePolicy) IsTerminal() bool {
	switch s.Status {
	case ShipFromStorePolicyStatusFailed:
		return true
	}
	return false
}

func (s *ShipFromStorePolicy) CanMoveTo(next ShipFromStorePolicyStatus) bool {
	switch s.Status {
	case ShipFromStorePolicyStatusNew:
		return next == ShipFromStorePolicyStatusFailed
	case ShipFromStorePolicyStatusQueued:
		return next == ShipFromStorePolicyStatusDone
	case ShipFromStorePolicyStatusRunning:
		return next == ShipFromStorePolicyStatusFailed
	case ShipFromStorePolicyStatusDone:
		return next == ShipFromStorePolicyStatusFailed
	}
	return false
}

func (s *ShipFromStorePolicy) MoveTo(next ShipFromStorePolicyStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store policy %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *ShipFromStorePolicy) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ShipFromStorePolicy) NetExposure() float64 {
	return math.Round((s.FloorValue+float64(s.Revision))*100) / 100
}

func (s *ShipFromStorePolicy) Copy() *ShipFromStorePolicy {
	return &ShipFromStorePolicy{
		Code:       s.Code,
		Title:      s.Title,
		FloorValue: s.FloorValue,
		Region:     s.Region,
		Revision:   s.Revision,
		Unit:       s.Unit,
		Status:     s.Status,
	}
}

func (s *ShipFromStorePolicy) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewShipFromStorePolicy starts a ship from store policy in status new.
func NewShipFromStorePolicy(code string, title string) *ShipFromStorePolicy {
	return &ShipFromStorePolicy{
		Code:       code,
		Title:      title,
		FloorValue: 0.0,
		Region:     "",
		Revision:   0,
		Unit:       "",
		Status:     ShipFromStorePolicyStatusNew,
	}
}
