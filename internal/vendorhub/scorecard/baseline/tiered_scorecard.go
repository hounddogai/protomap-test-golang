package baseline

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredScorecardPolicyStatus where a tiered scorecard policy is in its life cycle.
type TieredScorecardPolicyStatus string

const (
	TieredScorecardPolicyStatusRequested TieredScorecardPolicyStatus = "requested"
	TieredScorecardPolicyStatusGranted   TieredScorecardPolicyStatus = "granted"
	TieredScorecardPolicyStatusRevoked   TieredScorecardPolicyStatus = "revoked"
	TieredScorecardPolicyStatusExpired   TieredScorecardPolicyStatus = "expired"
)

// TieredScorecardPolicy is one tiered scorecard policy, with what the planners need to act on it.
type TieredScorecardPolicy struct {
	Code      string
	Name      string
	Discount  float64
	BatchSize int
	Budget    float64
	Category  string
	Threshold float64
	Source    string
	Status    TieredScorecardPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tsp *TieredScorecardPolicy) IsTerminal() bool {
	switch tsp.Status {
	case TieredScorecardPolicyStatusExpired:
		return true
	}
	return false
}

func (tsp *TieredScorecardPolicy) CanMoveTo(next TieredScorecardPolicyStatus) bool {
	switch tsp.Status {
	case TieredScorecardPolicyStatusRequested:
		switch next {
		case TieredScorecardPolicyStatusRevoked, TieredScorecardPolicyStatusExpired:
			return true
		}
		return false
	case TieredScorecardPolicyStatusGranted:
		return next == TieredScorecardPolicyStatusRevoked || next == TieredScorecardPolicyStatusExpired
	case TieredScorecardPolicyStatusRevoked:
		switch next {
		case TieredScorecardPolicyStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tsp *TieredScorecardPolicy) MoveTo(next TieredScorecardPolicyStatus) error {
	if !tsp.CanMoveTo(next) {
		return fmt.Errorf("tiered scorecard policy %v cannot move from %v to %v", tsp.Code, tsp.Status, next)
	}
	tsp.Status = next
	return nil
}

func (tsp *TieredScorecardPolicy) Label() string {
	return fmt.Sprintf("%v (%v)", tsp.Code, tsp.Name)
}

func (tsp *TieredScorecardPolicy) WeightedExposure() float64 {
	return math.Round(tsp.Threshold*tsp.Discount*100) / 100
}

func (tsp *TieredScorecardPolicy) Copy() *TieredScorecardPolicy {
	return &TieredScorecardPolicy{
		Code:      tsp.Code,
		Name:      tsp.Name,
		Discount:  tsp.Discount,
		BatchSize: tsp.BatchSize,
		Budget:    tsp.Budget,
		Category:  tsp.Category,
		Threshold: tsp.Threshold,
		Source:    tsp.Source,
		Status:    tsp.Status,
	}
}

func (tsp *TieredScorecardPolicy) GroupKey() string {
	return text.Normalize(tsp.Category)
}

// NewTieredScorecardPolicy starts a tiered scorecard policy in status requested.
func NewTieredScorecardPolicy(code string, name string) *TieredScorecardPolicy {
	return &TieredScorecardPolicy{
		Code:      code,
		Name:      name,
		Discount:  0.0,
		BatchSize: 0,
		Budget:    0.0,
		Category:  "",
		Threshold: 0.0,
		Source:    "",
		Status:    TieredScorecardPolicyStatusRequested,
	}
}
