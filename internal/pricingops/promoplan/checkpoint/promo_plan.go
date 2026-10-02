package checkpoint

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanPolicyStatus where a promo plan policy is in its life cycle.
type PromoPlanPolicyStatus string

const (
	PromoPlanPolicyStatusNew     PromoPlanPolicyStatus = "new"
	PromoPlanPolicyStatusQueued  PromoPlanPolicyStatus = "queued"
	PromoPlanPolicyStatusRunning PromoPlanPolicyStatus = "running"
	PromoPlanPolicyStatusDone    PromoPlanPolicyStatus = "done"
	PromoPlanPolicyStatusFailed  PromoPlanPolicyStatus = "failed"
)

// PromoPlanPolicy is the record of a promo plan policy and its current status.
type PromoPlanPolicy struct {
	Code         string
	Label        string
	Visible      bool
	Rate         float64
	StartsAt     int
	Capacity     int
	Country      string
	Limit        int
	LeadTimeDays int
	Status       PromoPlanPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanPolicy) IsTerminal() bool {
	switch p.Status {
	case PromoPlanPolicyStatusFailed:
		return true
	}
	return false
}

func (p *PromoPlanPolicy) CanMoveTo(next PromoPlanPolicyStatus) bool {
	switch p.Status {
	case PromoPlanPolicyStatusNew:
		switch next {
		case PromoPlanPolicyStatusFailed:
			return true
		}
		return false
	case PromoPlanPolicyStatusQueued:
		return next == PromoPlanPolicyStatusDone
	case PromoPlanPolicyStatusRunning:
		switch next {
		case PromoPlanPolicyStatusDone, PromoPlanPolicyStatusFailed:
			return true
		}
		return false
	case PromoPlanPolicyStatusDone:
		return next == PromoPlanPolicyStatusFailed
	}
	return false
}

func (p *PromoPlanPolicy) MoveTo(next PromoPlanPolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PromoPlanPolicy) ProjectedTotal() float64 {
	return math.Round((float64(p.Capacity)-p.Rate)*100) / 100
}

func (p *PromoPlanPolicy) Copy() *PromoPlanPolicy {
	return &PromoPlanPolicy{
		Code:         p.Code,
		Label:        p.Label,
		Visible:      p.Visible,
		Rate:         p.Rate,
		StartsAt:     p.StartsAt,
		Capacity:     p.Capacity,
		Country:      p.Country,
		Limit:        p.Limit,
		LeadTimeDays: p.LeadTimeDays,
		Status:       p.Status,
	}
}

func (p *PromoPlanPolicy) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPromoPlanPolicy starts a promo plan policy in status new.
func NewPromoPlanPolicy(code string, label string) *PromoPlanPolicy {
	return &PromoPlanPolicy{
		Code:         code,
		Label:        label,
		Visible:      false,
		Rate:         0.0,
		StartsAt:     0,
		Capacity:     0,
		Country:      "",
		Limit:        0,
		LeadTimeDays: 0,
		Status:       PromoPlanPolicyStatusNew,
	}
}
