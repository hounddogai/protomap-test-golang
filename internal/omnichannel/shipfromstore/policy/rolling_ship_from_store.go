// Package policy holds the rolling ship from store policy records of omnichannel's ship from store work, and
// the rules, stores, and calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingShipFromStorePolicyStatus where a rolling ship from store policy is in its life cycle.
type RollingShipFromStorePolicyStatus string

const (
	RollingShipFromStorePolicyStatusNew     RollingShipFromStorePolicyStatus = "new"
	RollingShipFromStorePolicyStatusQueued  RollingShipFromStorePolicyStatus = "queued"
	RollingShipFromStorePolicyStatusRunning RollingShipFromStorePolicyStatus = "running"
	RollingShipFromStorePolicyStatusDone    RollingShipFromStorePolicyStatus = "done"
	RollingShipFromStorePolicyStatusFailed  RollingShipFromStorePolicyStatus = "failed"
)

// RollingShipFromStorePolicy is the record of a rolling ship from store policy and its current status.
type RollingShipFromStorePolicy struct {
	Code       string
	Title      string
	Unit       string
	Currency   string
	PackSize   int
	Checksum   string
	Amount     float64
	Category   string
	FloorValue float64
	GraceDays  int
	Threshold  float64
	Status     RollingShipFromStorePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingShipFromStorePolicy) IsTerminal() bool {
	switch r.Status {
	case RollingShipFromStorePolicyStatusFailed:
		return true
	}
	return false
}

func (r *RollingShipFromStorePolicy) CanMoveTo(next RollingShipFromStorePolicyStatus) bool {
	switch r.Status {
	case RollingShipFromStorePolicyStatusNew:
		return next == RollingShipFromStorePolicyStatusQueued || next == RollingShipFromStorePolicyStatusDone
	case RollingShipFromStorePolicyStatusQueued:
		switch next {
		case RollingShipFromStorePolicyStatusRunning, RollingShipFromStorePolicyStatusDone:
			return true
		}
		return false
	case RollingShipFromStorePolicyStatusRunning:
		switch next {
		case RollingShipFromStorePolicyStatusFailed:
			return true
		}
		return false
	case RollingShipFromStorePolicyStatusDone:
		return next == RollingShipFromStorePolicyStatusFailed
	}
	return false
}

func (r *RollingShipFromStorePolicy) MoveTo(next RollingShipFromStorePolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling ship from store policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingShipFromStorePolicy) Label() string {
	return fmt.Sprintf("%v %v", "rolling ship from store policy", r.Code)
}

func (r *RollingShipFromStorePolicy) NetLoad() float64 {
	return math.Round((r.FloorValue-r.Amount)*100) / 100
}

func (r *RollingShipFromStorePolicy) Copy() *RollingShipFromStorePolicy {
	return &RollingShipFromStorePolicy{
		Code:       r.Code,
		Title:      r.Title,
		Unit:       r.Unit,
		Currency:   r.Currency,
		PackSize:   r.PackSize,
		Checksum:   r.Checksum,
		Amount:     r.Amount,
		Category:   r.Category,
		FloorValue: r.FloorValue,
		GraceDays:  r.GraceDays,
		Threshold:  r.Threshold,
		Status:     r.Status,
	}
}

func (r *RollingShipFromStorePolicy) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRollingShipFromStorePolicy starts a rolling ship from store policy in status new.
func NewRollingShipFromStorePolicy(code string, title string) *RollingShipFromStorePolicy {
	return &RollingShipFromStorePolicy{
		Code:       code,
		Title:      title,
		Unit:       "",
		Currency:   "",
		PackSize:   0,
		Checksum:   "",
		Amount:     0.0,
		Category:   "",
		FloorValue: 0.0,
		GraceDays:  0,
		Threshold:  0.0,
		Status:     RollingShipFromStorePolicyStatusNew,
	}
}
