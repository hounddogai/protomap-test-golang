package manifest

import (
	"fmt"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewScheduleStatus where a range review schedule is in its life cycle.
type RangeReviewScheduleStatus string

const (
	RangeReviewScheduleStatusProposed  RangeReviewScheduleStatus = "proposed"
	RangeReviewScheduleStatusApproved  RangeReviewScheduleStatus = "approved"
	RangeReviewScheduleStatusRejected  RangeReviewScheduleStatus = "rejected"
	RangeReviewScheduleStatusWithdrawn RangeReviewScheduleStatus = "withdrawn"
)

// RangeReviewSchedule is the record of a range review schedule and its current status.
type RangeReviewSchedule struct {
	Code    string
	Title   string
	Score   float64
	TaxCode string
	Name    string
	Country string
	Status  RangeReviewScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewSchedule) IsTerminal() bool {
	switch r.Status {
	case RangeReviewScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewSchedule) CanMoveTo(next RangeReviewScheduleStatus) bool {
	switch r.Status {
	case RangeReviewScheduleStatusProposed:
		switch next {
		case RangeReviewScheduleStatusApproved:
			return true
		}
		return false
	case RangeReviewScheduleStatusApproved:
		return next == RangeReviewScheduleStatusWithdrawn
	case RangeReviewScheduleStatusRejected:
		switch next {
		case RangeReviewScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewSchedule) MoveTo(next RangeReviewScheduleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review schedule %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewSchedule) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RangeReviewSchedule) MeasuredValue() float64 {
	return r.Score
}

func (r *RangeReviewSchedule) Copy() *RangeReviewSchedule {
	return &RangeReviewSchedule{
		Code:    r.Code,
		Title:   r.Title,
		Score:   r.Score,
		TaxCode: r.TaxCode,
		Name:    r.Name,
		Country: r.Country,
		Status:  r.Status,
	}
}

func (r *RangeReviewSchedule) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRangeReviewSchedule starts a range review schedule in status proposed.
func NewRangeReviewSchedule(code string, title string) *RangeReviewSchedule {
	return &RangeReviewSchedule{
		Code:    code,
		Title:   title,
		Score:   0.0,
		TaxCode: "",
		Name:    "",
		Country: "",
		Status:  RangeReviewScheduleStatusProposed,
	}
}

// NormalizeRangeReviewScheduleCode puts a range review schedule code in its canonical RRS- form.
func NormalizeRangeReviewScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRS-") {
		return clean
	}
	return fmt.Sprintf("RRS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRangeReviewSchedule runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewSchedule() int {
	policy := retry.DefaultPolicy("range-review-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
