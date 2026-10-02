package claim

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewExceptionStatus where a range review exception is in its life cycle.
type RangeReviewExceptionStatus string

const (
	RangeReviewExceptionStatusDraft     RangeReviewExceptionStatus = "draft"
	RangeReviewExceptionStatusPending   RangeReviewExceptionStatus = "pending"
	RangeReviewExceptionStatusActive    RangeReviewExceptionStatus = "active"
	RangeReviewExceptionStatusSuspended RangeReviewExceptionStatus = "suspended"
	RangeReviewExceptionStatusClosed    RangeReviewExceptionStatus = "closed"
)

// RangeReviewException is the record of a range review exception and its current status.
type RangeReviewException struct {
	Code     string
	Label    string
	PackSize int
	Score    float64
	EndsAt   int
	Amount   float64
	Segment  string
	Status   RangeReviewExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewException) IsTerminal() bool {
	switch r.Status {
	case RangeReviewExceptionStatusClosed:
		return true
	}
	return false
}

func (r *RangeReviewException) CanMoveTo(next RangeReviewExceptionStatus) bool {
	switch r.Status {
	case RangeReviewExceptionStatusDraft:
		return next == RangeReviewExceptionStatusActive || next == RangeReviewExceptionStatusClosed
	case RangeReviewExceptionStatusPending:
		return next == RangeReviewExceptionStatusClosed
	case RangeReviewExceptionStatusActive:
		switch next {
		case RangeReviewExceptionStatusSuspended, RangeReviewExceptionStatusClosed:
			return true
		}
		return false
	case RangeReviewExceptionStatusSuspended:
		return next == RangeReviewExceptionStatusClosed
	}
	return false
}

func (r *RangeReviewException) MoveTo(next RangeReviewExceptionStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review exception %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewException) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RangeReviewException) NetTotal() float64 {
	return math.Round((float64(r.PackSize)-r.Score)*100) / 100
}

func (r *RangeReviewException) Copy() *RangeReviewException {
	return &RangeReviewException{
		Code:     r.Code,
		Label:    r.Label,
		PackSize: r.PackSize,
		Score:    r.Score,
		EndsAt:   r.EndsAt,
		Amount:   r.Amount,
		Segment:  r.Segment,
		Status:   r.Status,
	}
}

func (r *RangeReviewException) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRangeReviewException starts a range review exception in status draft.
func NewRangeReviewException(code string, label string) *RangeReviewException {
	return &RangeReviewException{
		Code:     code,
		Label:    label,
		PackSize: 0,
		Score:    0.0,
		EndsAt:   0,
		Amount:   0.0,
		Segment:  "",
		Status:   RangeReviewExceptionStatusDraft,
	}
}

// RangeReviewExceptionStep is one step of the range review exception calculation.
type RangeReviewExceptionStep interface {
	Describe() string
	Adjust(item *RangeReviewException, value float64) float64
}

type RangeReviewExceptionEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewExceptionStep = (*RangeReviewExceptionEndsAtOffsetAdjuster)(nil)

func (r *RangeReviewExceptionEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", r.Weight)
}

func (r *RangeReviewExceptionEndsAtOffsetAdjuster) Adjust(item *RangeReviewException, value float64) float64 {
	return value + float64(item.EndsAt)*r.Weight
}

type CapRangeReviewExceptionAdjuster struct {
	Cap float64
}

var _ RangeReviewExceptionStep = (*CapRangeReviewExceptionAdjuster)(nil)

func (c *CapRangeReviewExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewExceptionAdjuster) Adjust(item *RangeReviewException, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRangeReviewExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewExceptionStep = (*FlaggedRangeReviewExceptionAdjuster)(nil)

func (f *FlaggedRangeReviewExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewExceptionAdjuster) Adjust(item *RangeReviewException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RangeReviewExceptionEngine runs the range review exception steps in order and keeps a trace of each.
type RangeReviewExceptionEngine struct {
	Steps   []RangeReviewExceptionStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewExceptionEngine) Price(item *RangeReviewException) float64 {
	current := item.NetTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RangeReviewExceptionEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewExceptionEngine) EvaluateAll(items []*RangeReviewException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRangeReviewExceptionEngine(flagsValue *flags.Registry) *RangeReviewExceptionEngine {
	return &RangeReviewExceptionEngine{
		Steps: []RangeReviewExceptionStep{
			&RangeReviewExceptionEndsAtOffsetAdjuster{Weight: 0.55},
			&CapRangeReviewExceptionAdjuster{Cap: 8128.0},
			&FlaggedRangeReviewExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-exception-global",
				Percent: -8.0,
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 34906.1,
	}
}

func RangeReviewExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RangeReviewExceptionBudgetFit counts how many amounts fit in a budget of 3550.0, in order.
func RangeReviewExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3550.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
