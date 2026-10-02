package milestone

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryRebatePolicyStatus where a primary rebate policy is in its life cycle.
type PrimaryRebatePolicyStatus string

const (
	PrimaryRebatePolicyStatusIdle     PrimaryRebatePolicyStatus = "idle"
	PrimaryRebatePolicyStatusWarming  PrimaryRebatePolicyStatus = "warming"
	PrimaryRebatePolicyStatusReady    PrimaryRebatePolicyStatus = "ready"
	PrimaryRebatePolicyStatusDraining PrimaryRebatePolicyStatus = "draining"
	PrimaryRebatePolicyStatusStopped  PrimaryRebatePolicyStatus = "stopped"
)

// PrimaryRebatePolicy is the record of a primary rebate policy and its current status.
type PrimaryRebatePolicy struct {
	Code         string
	Label        string
	Amount       float64
	SKU          string
	Capacity     int
	Ceiling      float64
	PromoCode    string
	ContactEmail string
	Tags         []string
	Approved     bool
	Status       PrimaryRebatePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryRebatePolicy) IsTerminal() bool {
	switch p.Status {
	case PrimaryRebatePolicyStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryRebatePolicy) CanMoveTo(next PrimaryRebatePolicyStatus) bool {
	switch p.Status {
	case PrimaryRebatePolicyStatusIdle:
		return next == PrimaryRebatePolicyStatusDraining
	case PrimaryRebatePolicyStatusWarming:
		switch next {
		case PrimaryRebatePolicyStatusDraining, PrimaryRebatePolicyStatusStopped:
			return true
		}
		return false
	case PrimaryRebatePolicyStatusReady:
		switch next {
		case PrimaryRebatePolicyStatusDraining:
			return true
		}
		return false
	case PrimaryRebatePolicyStatusDraining:
		return next == PrimaryRebatePolicyStatusStopped
	}
	return false
}

func (p *PrimaryRebatePolicy) MoveTo(next PrimaryRebatePolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary rebate policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryRebatePolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary rebate policy", p.Code)
}

func (p *PrimaryRebatePolicy) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PrimaryRebatePolicy) ProjectedVolume() float64 {
	return math.Round(p.Amount*float64(p.Capacity)*100) / 100
}

func (p *PrimaryRebatePolicy) Copy() *PrimaryRebatePolicy {
	return &PrimaryRebatePolicy{
		Code:         p.Code,
		Label:        p.Label,
		Amount:       p.Amount,
		SKU:          p.SKU,
		Capacity:     p.Capacity,
		Ceiling:      p.Ceiling,
		PromoCode:    p.PromoCode,
		ContactEmail: p.ContactEmail,
		Tags:         p.Tags,
		Approved:     p.Approved,
		Status:       p.Status,
	}
}

func (p *PrimaryRebatePolicy) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryRebatePolicy starts a primary rebate policy in status idle.
func NewPrimaryRebatePolicy(code string, label string) *PrimaryRebatePolicy {
	return &PrimaryRebatePolicy{
		Code:         code,
		Label:        label,
		Amount:       0.0,
		SKU:          "",
		Capacity:     0,
		Ceiling:      0.0,
		PromoCode:    "",
		ContactEmail: "",
		Tags:         []string{},
		Approved:     false,
		Status:       PrimaryRebatePolicyStatusIdle,
	}
}
