package budget

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyClearancePolicyStatus where a legacy clearance policy is in its life cycle.
type LegacyClearancePolicyStatus string

const (
	LegacyClearancePolicyStatusNew     LegacyClearancePolicyStatus = "new"
	LegacyClearancePolicyStatusQueued  LegacyClearancePolicyStatus = "queued"
	LegacyClearancePolicyStatusRunning LegacyClearancePolicyStatus = "running"
	LegacyClearancePolicyStatusDone    LegacyClearancePolicyStatus = "done"
	LegacyClearancePolicyStatusFailed  LegacyClearancePolicyStatus = "failed"
)

// LegacyClearancePolicy is one legacy clearance policy, with what the planners need to act on it.
type LegacyClearancePolicy struct {
	Code      string
	Title     string
	Discount  float64
	TaxCode   string
	Retries   int
	Threshold float64
	Name      string
	Minimum   float64
	ListPrice float64
	Amount    float64
	BatchSize int
	Status    LegacyClearancePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyClearancePolicy) IsTerminal() bool {
	switch l.Status {
	case LegacyClearancePolicyStatusFailed:
		return true
	}
	return false
}

func (l *LegacyClearancePolicy) CanMoveTo(next LegacyClearancePolicyStatus) bool {
	switch l.Status {
	case LegacyClearancePolicyStatusNew:
		return next == LegacyClearancePolicyStatusRunning
	case LegacyClearancePolicyStatusQueued:
		switch next {
		case LegacyClearancePolicyStatusRunning:
			return true
		}
		return false
	case LegacyClearancePolicyStatusRunning:
		return next == LegacyClearancePolicyStatusFailed
	case LegacyClearancePolicyStatusDone:
		switch next {
		case LegacyClearancePolicyStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyClearancePolicy) MoveTo(next LegacyClearancePolicyStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy clearance policy %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyClearancePolicy) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyClearancePolicy) ProjectedValue() float64 {
	return math.Round((l.Minimum+float64(l.BatchSize))*100) / 100
}

func (l *LegacyClearancePolicy) Copy() *LegacyClearancePolicy {
	return &LegacyClearancePolicy{
		Code:      l.Code,
		Title:     l.Title,
		Discount:  l.Discount,
		TaxCode:   l.TaxCode,
		Retries:   l.Retries,
		Threshold: l.Threshold,
		Name:      l.Name,
		Minimum:   l.Minimum,
		ListPrice: l.ListPrice,
		Amount:    l.Amount,
		BatchSize: l.BatchSize,
		Status:    l.Status,
	}
}

func (l *LegacyClearancePolicy) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyClearancePolicy starts a legacy clearance policy in status new.
func NewLegacyClearancePolicy(code string, title string) *LegacyClearancePolicy {
	return &LegacyClearancePolicy{
		Code:      code,
		Title:     title,
		Discount:  0.0,
		TaxCode:   "",
		Retries:   0,
		Threshold: 0.0,
		Name:      "",
		Minimum:   0.0,
		ListPrice: 0.0,
		Amount:    0.0,
		BatchSize: 0,
		Status:    LegacyClearancePolicyStatusNew,
	}
}
