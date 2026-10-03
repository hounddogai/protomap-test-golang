package recorditem

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewAllocationStatus where a range review allocation is in its life cycle.
type RangeReviewAllocationStatus string

const (
	RangeReviewAllocationStatusProposed  RangeReviewAllocationStatus = "proposed"
	RangeReviewAllocationStatusApproved  RangeReviewAllocationStatus = "approved"
	RangeReviewAllocationStatusRejected  RangeReviewAllocationStatus = "rejected"
	RangeReviewAllocationStatusWithdrawn RangeReviewAllocationStatus = "withdrawn"
)

// RangeReviewAllocation is a range review allocation as the range review team keeps it.
type RangeReviewAllocation struct {
	Code     string
	Name     string
	Rate     float64
	StartsAt int
	Unit     string
	Status   RangeReviewAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewAllocation) IsTerminal() bool {
	switch r.Status {
	case RangeReviewAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewAllocation) CanMoveTo(next RangeReviewAllocationStatus) bool {
	switch r.Status {
	case RangeReviewAllocationStatusProposed:
		switch next {
		case RangeReviewAllocationStatusWithdrawn:
			return true
		}
		return false
	case RangeReviewAllocationStatusApproved:
		return next == RangeReviewAllocationStatusRejected || next == RangeReviewAllocationStatusWithdrawn
	case RangeReviewAllocationStatusRejected:
		switch next {
		case RangeReviewAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewAllocation) MoveTo(next RangeReviewAllocationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review allocation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewAllocation) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RangeReviewAllocation) WeightedExposure() float64 {
	return math.Round(float64(r.StartsAt)*r.Rate*100) / 100
}

func (r *RangeReviewAllocation) Copy() *RangeReviewAllocation {
	return &RangeReviewAllocation{
		Code:     r.Code,
		Name:     r.Name,
		Rate:     r.Rate,
		StartsAt: r.StartsAt,
		Unit:     r.Unit,
		Status:   r.Status,
	}
}

func (r *RangeReviewAllocation) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRangeReviewAllocation starts a range review allocation in status proposed.
func NewRangeReviewAllocation(code string, name string) *RangeReviewAllocation {
	return &RangeReviewAllocation{
		Code:     code,
		Name:     name,
		Rate:     0.0,
		StartsAt: 0,
		Unit:     "",
		Status:   RangeReviewAllocationStatusProposed,
	}
}

// ClassifyRangeReviewAllocation names the band a range review allocation score falls in.
func ClassifyRangeReviewAllocation(score float64) string {
	if score < 40.1 {
		return "watch"
	}
	if score < 97.1 {
		return "minimal"
	}
	return "low"
}

func MergeRangeReviewAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
