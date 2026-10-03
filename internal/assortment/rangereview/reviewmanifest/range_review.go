package reviewmanifest

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewPolicyStatus where a range review policy is in its life cycle.
type RangeReviewPolicyStatus string

const (
	RangeReviewPolicyStatusIdle     RangeReviewPolicyStatus = "idle"
	RangeReviewPolicyStatusWarming  RangeReviewPolicyStatus = "warming"
	RangeReviewPolicyStatusReady    RangeReviewPolicyStatus = "ready"
	RangeReviewPolicyStatusDraining RangeReviewPolicyStatus = "draining"
	RangeReviewPolicyStatusStopped  RangeReviewPolicyStatus = "stopped"
)

// RangeReviewPolicy is a range review policy. Its code is unique within a tenant.
type RangeReviewPolicy struct {
	Code      string
	Title     string
	Threshold float64
	Cost      float64
	Ceiling   float64
	Checksum  string
	Status    RangeReviewPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewPolicy) IsTerminal() bool {
	switch r.Status {
	case RangeReviewPolicyStatusStopped:
		return true
	}
	return false
}

func (r *RangeReviewPolicy) CanMoveTo(next RangeReviewPolicyStatus) bool {
	switch r.Status {
	case RangeReviewPolicyStatusIdle:
		return next == RangeReviewPolicyStatusWarming || next == RangeReviewPolicyStatusDraining
	case RangeReviewPolicyStatusWarming:
		switch next {
		case RangeReviewPolicyStatusReady, RangeReviewPolicyStatusDraining:
			return true
		}
		return false
	case RangeReviewPolicyStatusReady:
		switch next {
		case RangeReviewPolicyStatusDraining:
			return true
		}
		return false
	case RangeReviewPolicyStatusDraining:
		return next == RangeReviewPolicyStatusStopped
	}
	return false
}

func (r *RangeReviewPolicy) MoveTo(next RangeReviewPolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewPolicy) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RangeReviewPolicy) AdjustedValue() float64 {
	return math.Round((r.Cost+r.Threshold)*100) / 100
}

func (r *RangeReviewPolicy) Copy() *RangeReviewPolicy {
	return &RangeReviewPolicy{
		Code:      r.Code,
		Title:     r.Title,
		Threshold: r.Threshold,
		Cost:      r.Cost,
		Ceiling:   r.Ceiling,
		Checksum:  r.Checksum,
		Status:    r.Status,
	}
}

func (r *RangeReviewPolicy) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewPolicy starts a range review policy in status idle.
func NewRangeReviewPolicy(code string, title string) *RangeReviewPolicy {
	return &RangeReviewPolicy{
		Code:      code,
		Title:     title,
		Threshold: 0.0,
		Cost:      0.0,
		Ceiling:   0.0,
		Checksum:  "",
		Status:    RangeReviewPolicyStatusIdle,
	}
}
