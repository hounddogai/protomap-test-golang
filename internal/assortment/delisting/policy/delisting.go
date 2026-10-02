// Package policy holds the delisting policy records of assortment's delisting work, and the rules, stores,
// and calculations around them.
package policy

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingPolicyStatus where a delisting policy is in its life cycle.
type DelistingPolicyStatus string

const (
	DelistingPolicyStatusPlanned    DelistingPolicyStatus = "planned"
	DelistingPolicyStatusScheduled  DelistingPolicyStatus = "scheduled"
	DelistingPolicyStatusInProgress DelistingPolicyStatus = "in_progress"
	DelistingPolicyStatusCompleted  DelistingPolicyStatus = "completed"
	DelistingPolicyStatusCancelled  DelistingPolicyStatus = "cancelled"
)

// DelistingPolicy is one delisting policy, with what the planners need to act on it.
type DelistingPolicy struct {
	Code       string
	Title      string
	UpdatedAt  int
	Ceiling    float64
	ListPrice  float64
	FloorValue float64
	Brand      string
	VendorID   string
	Status     DelistingPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingPolicy) IsTerminal() bool {
	switch d.Status {
	case DelistingPolicyStatusCancelled:
		return true
	}
	return false
}

func (d *DelistingPolicy) CanMoveTo(next DelistingPolicyStatus) bool {
	switch d.Status {
	case DelistingPolicyStatusPlanned:
		return next == DelistingPolicyStatusCancelled
	case DelistingPolicyStatusScheduled:
		switch next {
		case DelistingPolicyStatusCancelled:
			return true
		}
		return false
	case DelistingPolicyStatusInProgress:
		return next == DelistingPolicyStatusCompleted || next == DelistingPolicyStatusCancelled
	case DelistingPolicyStatusCompleted:
		switch next {
		case DelistingPolicyStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingPolicy) MoveTo(next DelistingPolicyStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting policy %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingPolicy) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DelistingPolicy) EffectiveLoad() float64 {
	return math.Round(d.FloorValue*d.Ceiling*100) / 100
}

func (d *DelistingPolicy) Copy() *DelistingPolicy {
	return &DelistingPolicy{
		Code:       d.Code,
		Title:      d.Title,
		UpdatedAt:  d.UpdatedAt,
		Ceiling:    d.Ceiling,
		ListPrice:  d.ListPrice,
		FloorValue: d.FloorValue,
		Brand:      d.Brand,
		VendorID:   d.VendorID,
		Status:     d.Status,
	}
}

func (d *DelistingPolicy) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDelistingPolicy starts a delisting policy in status planned.
func NewDelistingPolicy(code string, title string) *DelistingPolicy {
	return &DelistingPolicy{
		Code:       code,
		Title:      title,
		UpdatedAt:  0,
		Ceiling:    0.0,
		ListPrice:  0.0,
		FloorValue: 0.0,
		Brand:      "",
		VendorID:   "",
		Status:     DelistingPolicyStatusPlanned,
	}
}
