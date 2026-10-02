// Package policy holds the fee policy records of marketplace's fee work, and the rules, stores, and
// calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeePolicyStatus where a fee policy is in its life cycle.
type FeePolicyStatus string

const (
	FeePolicyStatusIdle     FeePolicyStatus = "idle"
	FeePolicyStatusWarming  FeePolicyStatus = "warming"
	FeePolicyStatusReady    FeePolicyStatus = "ready"
	FeePolicyStatusDraining FeePolicyStatus = "draining"
	FeePolicyStatusStopped  FeePolicyStatus = "stopped"
)

// FeePolicy is a fee policy as the fee team keeps it.
type FeePolicy struct {
	Code         string
	Name         string
	ExternalRef  string
	Source       string
	Budget       float64
	PackSize     int
	Active       bool
	ListPrice    float64
	VendorID     string
	ReorderPoint int
	Status       FeePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeePolicy) IsTerminal() bool {
	switch f.Status {
	case FeePolicyStatusStopped:
		return true
	}
	return false
}

func (f *FeePolicy) CanMoveTo(next FeePolicyStatus) bool {
	switch f.Status {
	case FeePolicyStatusIdle:
		return next == FeePolicyStatusWarming || next == FeePolicyStatusStopped
	case FeePolicyStatusWarming:
		switch next {
		case FeePolicyStatusReady:
			return true
		}
		return false
	case FeePolicyStatusReady:
		switch next {
		case FeePolicyStatusDraining, FeePolicyStatusStopped:
			return true
		}
		return false
	case FeePolicyStatusDraining:
		return next == FeePolicyStatusStopped
	}
	return false
}

func (f *FeePolicy) MoveTo(next FeePolicyStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee policy %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeePolicy) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Name)
}

func (f *FeePolicy) NetValue() float64 {
	return math.Round(float64(f.PackSize)*f.Budget*100) / 100
}

func (f *FeePolicy) Copy() *FeePolicy {
	return &FeePolicy{
		Code:         f.Code,
		Name:         f.Name,
		ExternalRef:  f.ExternalRef,
		Source:       f.Source,
		Budget:       f.Budget,
		PackSize:     f.PackSize,
		Active:       f.Active,
		ListPrice:    f.ListPrice,
		VendorID:     f.VendorID,
		ReorderPoint: f.ReorderPoint,
		Status:       f.Status,
	}
}

func (f *FeePolicy) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFeePolicy starts a fee policy in status idle.
func NewFeePolicy(code string, name string) *FeePolicy {
	return &FeePolicy{
		Code:         code,
		Name:         name,
		ExternalRef:  "",
		Source:       "",
		Budget:       0.0,
		PackSize:     0,
		Active:       false,
		ListPrice:    0.0,
		VendorID:     "",
		ReorderPoint: 0,
		Status:       FeePolicyStatusIdle,
	}
}
