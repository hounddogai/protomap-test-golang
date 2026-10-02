// Package policy holds the demand policy records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package policy

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandPolicyStatus where a demand policy is in its life cycle.
type DemandPolicyStatus string

const (
	DemandPolicyStatusIdle     DemandPolicyStatus = "idle"
	DemandPolicyStatusWarming  DemandPolicyStatus = "warming"
	DemandPolicyStatusReady    DemandPolicyStatus = "ready"
	DemandPolicyStatusDraining DemandPolicyStatus = "draining"
	DemandPolicyStatusStopped  DemandPolicyStatus = "stopped"
)

// DemandPolicy is a demand policy. Its code is unique within a tenant.
type DemandPolicy struct {
	Code     string
	Title    string
	VendorID string
	Category string
	Rate     float64
	Status   DemandPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandPolicy) IsTerminal() bool {
	switch d.Status {
	case DemandPolicyStatusStopped:
		return true
	}
	return false
}

func (d *DemandPolicy) CanMoveTo(next DemandPolicyStatus) bool {
	switch d.Status {
	case DemandPolicyStatusIdle:
		return next == DemandPolicyStatusWarming
	case DemandPolicyStatusWarming:
		switch next {
		case DemandPolicyStatusDraining, DemandPolicyStatusStopped:
			return true
		}
		return false
	case DemandPolicyStatusReady:
		switch next {
		case DemandPolicyStatusDraining:
			return true
		}
		return false
	case DemandPolicyStatusDraining:
		switch next {
		case DemandPolicyStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DemandPolicy) MoveTo(next DemandPolicyStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand policy %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandPolicy) Label() string {
	return fmt.Sprintf("%v %v", "demand policy", d.Code)
}

func (d *DemandPolicy) MeasuredValue() float64 {
	return d.Rate
}

func (d *DemandPolicy) Copy() *DemandPolicy {
	return &DemandPolicy{
		Code:     d.Code,
		Title:    d.Title,
		VendorID: d.VendorID,
		Category: d.Category,
		Rate:     d.Rate,
		Status:   d.Status,
	}
}

func (d *DemandPolicy) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDemandPolicy starts a demand policy in status idle.
func NewDemandPolicy(code string, title string) *DemandPolicy {
	return &DemandPolicy{
		Code:     code,
		Title:    title,
		VendorID: "",
		Category: "",
		Rate:     0.0,
		Status:   DemandPolicyStatusIdle,
	}
}
