// Package policy holds the planogram policy records of assortment's planogram work, and the rules, stores,
// and calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramPolicyStatus where a planogram policy is in its life cycle.
type PlanogramPolicyStatus string

const (
	PlanogramPolicyStatusRequested PlanogramPolicyStatus = "requested"
	PlanogramPolicyStatusGranted   PlanogramPolicyStatus = "granted"
	PlanogramPolicyStatusRevoked   PlanogramPolicyStatus = "revoked"
	PlanogramPolicyStatusExpired   PlanogramPolicyStatus = "expired"
)

// PlanogramPolicy is the record of a planogram policy and its current status.
type PlanogramPolicy struct {
	Code      string
	Title     string
	UnitPrice float64
	Archived  bool
	Checksum  string
	PackSize  int
	Discount  float64
	Status    PlanogramPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramPolicy) IsTerminal() bool {
	switch p.Status {
	case PlanogramPolicyStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramPolicy) CanMoveTo(next PlanogramPolicyStatus) bool {
	switch p.Status {
	case PlanogramPolicyStatusRequested:
		return next == PlanogramPolicyStatusGranted || next == PlanogramPolicyStatusRevoked
	case PlanogramPolicyStatusGranted:
		switch next {
		case PlanogramPolicyStatusRevoked:
			return true
		}
		return false
	case PlanogramPolicyStatusRevoked:
		return next == PlanogramPolicyStatusExpired
	}
	return false
}

func (p *PlanogramPolicy) MoveTo(next PlanogramPolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramPolicy) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PlanogramPolicy) ProjectedVolume() float64 {
	return math.Round(p.UnitPrice*float64(p.PackSize)*100) / 100
}

func (p *PlanogramPolicy) Copy() *PlanogramPolicy {
	return &PlanogramPolicy{
		Code:      p.Code,
		Title:     p.Title,
		UnitPrice: p.UnitPrice,
		Archived:  p.Archived,
		Checksum:  p.Checksum,
		PackSize:  p.PackSize,
		Discount:  p.Discount,
		Status:    p.Status,
	}
}

func (p *PlanogramPolicy) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPlanogramPolicy starts a planogram policy in status requested.
func NewPlanogramPolicy(code string, title string) *PlanogramPolicy {
	return &PlanogramPolicy{
		Code:      code,
		Title:     title,
		UnitPrice: 0.0,
		Archived:  false,
		Checksum:  "",
		PackSize:  0,
		Discount:  0.0,
		Status:    PlanogramPolicyStatusRequested,
	}
}
