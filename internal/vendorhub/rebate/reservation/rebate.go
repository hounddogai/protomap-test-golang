package reservation

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebatePolicyStatus where a rebate policy is in its life cycle.
type RebatePolicyStatus string

const (
	RebatePolicyStatusCreated   RebatePolicyStatus = "created"
	RebatePolicyStatusValidated RebatePolicyStatus = "validated"
	RebatePolicyStatusPublished RebatePolicyStatus = "published"
	RebatePolicyStatusRetired   RebatePolicyStatus = "retired"
)

// RebatePolicy is a rebate policy as the rebate team keeps it.
type RebatePolicy struct {
	Code         string
	Title        string
	Active       bool
	Revision     int
	DiscountRate float64
	Locale       string
	Status       RebatePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebatePolicy) IsTerminal() bool {
	switch r.Status {
	case RebatePolicyStatusRetired:
		return true
	}
	return false
}

func (r *RebatePolicy) CanMoveTo(next RebatePolicyStatus) bool {
	switch r.Status {
	case RebatePolicyStatusCreated:
		return next == RebatePolicyStatusValidated
	case RebatePolicyStatusValidated:
		switch next {
		case RebatePolicyStatusPublished, RebatePolicyStatusRetired:
			return true
		}
		return false
	case RebatePolicyStatusPublished:
		return next == RebatePolicyStatusRetired
	}
	return false
}

func (r *RebatePolicy) MoveTo(next RebatePolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RebatePolicy) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RebatePolicy) WeightedExposure() float64 {
	return math.Round(float64(r.Revision)*r.DiscountRate*100) / 100
}

func (r *RebatePolicy) Copy() *RebatePolicy {
	return &RebatePolicy{
		Code:         r.Code,
		Title:        r.Title,
		Active:       r.Active,
		Revision:     r.Revision,
		DiscountRate: r.DiscountRate,
		Locale:       r.Locale,
		Status:       r.Status,
	}
}

func (r *RebatePolicy) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRebatePolicy starts a rebate policy in status created.
func NewRebatePolicy(code string, title string) *RebatePolicy {
	return &RebatePolicy{
		Code:         code,
		Title:        title,
		Active:       false,
		Revision:     0,
		DiscountRate: 0.0,
		Locale:       "",
		Status:       RebatePolicyStatusCreated,
	}
}
