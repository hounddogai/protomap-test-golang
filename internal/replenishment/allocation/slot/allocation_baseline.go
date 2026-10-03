package slot

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationBaselineStatus where a allocation baseline is in its life cycle.
type AllocationBaselineStatus string

const (
	AllocationBaselineStatusDraft     AllocationBaselineStatus = "draft"
	AllocationBaselineStatusPending   AllocationBaselineStatus = "pending"
	AllocationBaselineStatusActive    AllocationBaselineStatus = "active"
	AllocationBaselineStatusSuspended AllocationBaselineStatus = "suspended"
	AllocationBaselineStatusClosed    AllocationBaselineStatus = "closed"
)

// AllocationBaseline is the record of a allocation baseline and its current status.
type AllocationBaseline struct {
	Code       string
	Title      string
	Timezone   string
	BasketSize int
	CreatedAt  int
	Label      string
	Status     AllocationBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationBaseline) IsTerminal() bool {
	switch a.Status {
	case AllocationBaselineStatusClosed:
		return true
	}
	return false
}

func (a *AllocationBaseline) CanMoveTo(next AllocationBaselineStatus) bool {
	switch a.Status {
	case AllocationBaselineStatusDraft:
		return next == AllocationBaselineStatusPending || next == AllocationBaselineStatusClosed
	case AllocationBaselineStatusPending:
		return next == AllocationBaselineStatusActive || next == AllocationBaselineStatusClosed
	case AllocationBaselineStatusActive:
		switch next {
		case AllocationBaselineStatusClosed:
			return true
		}
		return false
	case AllocationBaselineStatusSuspended:
		return next == AllocationBaselineStatusClosed
	}
	return false
}

func (a *AllocationBaseline) MoveTo(next AllocationBaselineStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation baseline %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AllocationBaseline) NetLoad() float64 {
	return math.Round((float64(a.BasketSize)+float64(a.CreatedAt))*100) / 100
}

func (a *AllocationBaseline) Copy() *AllocationBaseline {
	return &AllocationBaseline{
		Code:       a.Code,
		Title:      a.Title,
		Timezone:   a.Timezone,
		BasketSize: a.BasketSize,
		CreatedAt:  a.CreatedAt,
		Label:      a.Label,
		Status:     a.Status,
	}
}

func (a *AllocationBaseline) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAllocationBaseline starts a allocation baseline in status draft.
func NewAllocationBaseline(code string, title string) *AllocationBaseline {
	return &AllocationBaseline{
		Code:       code,
		Title:      title,
		Timezone:   "",
		BasketSize: 0,
		CreatedAt:  0,
		Label:      "",
		Status:     AllocationBaselineStatusDraft,
	}
}

func AllocationBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbeAllocationBaseline runs the default retry policy against a probe that succeeds late.
func ProbeAllocationBaseline() int {
	policy := retry.DefaultPolicy("allocation-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AllocationBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyAllocationBaseline names the band a allocation baseline score falls in.
func ClassifyAllocationBaseline(score float64) string {
	if score < 28.2 {
		return "critical"
	}
	if score < 84.5 {
		return "elevated"
	}
	if score < 84.8 {
		return "ok"
	}
	return "low"
}
