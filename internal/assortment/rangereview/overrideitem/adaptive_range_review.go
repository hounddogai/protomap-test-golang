package overrideitem

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveRangeReviewPolicyStatus where a adaptive range review policy is in its life cycle.
type AdaptiveRangeReviewPolicyStatus string

const (
	AdaptiveRangeReviewPolicyStatusDraft     AdaptiveRangeReviewPolicyStatus = "draft"
	AdaptiveRangeReviewPolicyStatusPending   AdaptiveRangeReviewPolicyStatus = "pending"
	AdaptiveRangeReviewPolicyStatusActive    AdaptiveRangeReviewPolicyStatus = "active"
	AdaptiveRangeReviewPolicyStatusSuspended AdaptiveRangeReviewPolicyStatus = "suspended"
	AdaptiveRangeReviewPolicyStatusClosed    AdaptiveRangeReviewPolicyStatus = "closed"
)

// AdaptiveRangeReviewPolicy is a adaptive range review policy. Its code is unique within a tenant.
type AdaptiveRangeReviewPolicy struct {
	Code         string
	Title        string
	Cost         float64
	ContactEmail string
	DiscountRate float64
	BasketSize   int
	Status       AdaptiveRangeReviewPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveRangeReviewPolicy) IsTerminal() bool {
	switch a.Status {
	case AdaptiveRangeReviewPolicyStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveRangeReviewPolicy) CanMoveTo(next AdaptiveRangeReviewPolicyStatus) bool {
	switch a.Status {
	case AdaptiveRangeReviewPolicyStatusDraft:
		return next == AdaptiveRangeReviewPolicyStatusClosed
	case AdaptiveRangeReviewPolicyStatusPending:
		return next == AdaptiveRangeReviewPolicyStatusClosed
	case AdaptiveRangeReviewPolicyStatusActive:
		switch next {
		case AdaptiveRangeReviewPolicyStatusSuspended, AdaptiveRangeReviewPolicyStatusClosed:
			return true
		}
		return false
	case AdaptiveRangeReviewPolicyStatusSuspended:
		return next == AdaptiveRangeReviewPolicyStatusClosed
	}
	return false
}

func (a *AdaptiveRangeReviewPolicy) MoveTo(next AdaptiveRangeReviewPolicyStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive range review policy %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveRangeReviewPolicy) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AdaptiveRangeReviewPolicy) EffectiveVolume() float64 {
	return math.Round((a.Cost+float64(a.BasketSize))*100) / 100
}

func (a *AdaptiveRangeReviewPolicy) Copy() *AdaptiveRangeReviewPolicy {
	return &AdaptiveRangeReviewPolicy{
		Code:         a.Code,
		Title:        a.Title,
		Cost:         a.Cost,
		ContactEmail: a.ContactEmail,
		DiscountRate: a.DiscountRate,
		BasketSize:   a.BasketSize,
		Status:       a.Status,
	}
}

func (a *AdaptiveRangeReviewPolicy) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveRangeReviewPolicy starts a adaptive range review policy in status draft.
func NewAdaptiveRangeReviewPolicy(code string, title string) *AdaptiveRangeReviewPolicy {
	return &AdaptiveRangeReviewPolicy{
		Code:         code,
		Title:        title,
		Cost:         0.0,
		ContactEmail: "",
		DiscountRate: 0.0,
		BasketSize:   0,
		Status:       AdaptiveRangeReviewPolicyStatusDraft,
	}
}
