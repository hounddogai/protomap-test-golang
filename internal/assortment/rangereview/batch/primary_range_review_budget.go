package batch

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryRangeReviewBudgetStatus where a primary range review budget is in its life cycle.
type PrimaryRangeReviewBudgetStatus string

const (
	PrimaryRangeReviewBudgetStatusDraft     PrimaryRangeReviewBudgetStatus = "draft"
	PrimaryRangeReviewBudgetStatusPending   PrimaryRangeReviewBudgetStatus = "pending"
	PrimaryRangeReviewBudgetStatusActive    PrimaryRangeReviewBudgetStatus = "active"
	PrimaryRangeReviewBudgetStatusSuspended PrimaryRangeReviewBudgetStatus = "suspended"
	PrimaryRangeReviewBudgetStatusClosed    PrimaryRangeReviewBudgetStatus = "closed"
)

// PrimaryRangeReviewBudget is a primary range review budget. Its code is unique within a tenant.
type PrimaryRangeReviewBudget struct {
	Code         string
	Label        string
	WindowDays   int
	ContactEmail string
	DiscountRate float64
	ShelfCode    string
	Status       PrimaryRangeReviewBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryRangeReviewBudget) IsTerminal() bool {
	switch p.Status {
	case PrimaryRangeReviewBudgetStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryRangeReviewBudget) CanMoveTo(next PrimaryRangeReviewBudgetStatus) bool {
	switch p.Status {
	case PrimaryRangeReviewBudgetStatusDraft:
		switch next {
		case PrimaryRangeReviewBudgetStatusPending, PrimaryRangeReviewBudgetStatusSuspended:
			return true
		}
		return false
	case PrimaryRangeReviewBudgetStatusPending:
		return next == PrimaryRangeReviewBudgetStatusActive
	case PrimaryRangeReviewBudgetStatusActive:
		return next == PrimaryRangeReviewBudgetStatusClosed
	case PrimaryRangeReviewBudgetStatusSuspended:
		return next == PrimaryRangeReviewBudgetStatusClosed
	}
	return false
}

func (p *PrimaryRangeReviewBudget) MoveTo(next PrimaryRangeReviewBudgetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary range review budget %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryRangeReviewBudget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary range review budget", p.Code)
}

func (p *PrimaryRangeReviewBudget) EffectiveVolume() float64 {
	return math.Round(float64(p.WindowDays)*p.DiscountRate*100) / 100
}

func (p *PrimaryRangeReviewBudget) Copy() *PrimaryRangeReviewBudget {
	return &PrimaryRangeReviewBudget{
		Code:         p.Code,
		Label:        p.Label,
		WindowDays:   p.WindowDays,
		ContactEmail: p.ContactEmail,
		DiscountRate: p.DiscountRate,
		ShelfCode:    p.ShelfCode,
		Status:       p.Status,
	}
}

func (p *PrimaryRangeReviewBudget) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryRangeReviewBudget starts a primary range review budget in status draft.
func NewPrimaryRangeReviewBudget(code string, label string) *PrimaryRangeReviewBudget {
	return &PrimaryRangeReviewBudget{
		Code:         code,
		Label:        label,
		WindowDays:   0,
		ContactEmail: "",
		DiscountRate: 0.0,
		ShelfCode:    "",
		Status:       PrimaryRangeReviewBudgetStatusDraft,
	}
}

// NormalizePrimaryRangeReviewBudgetCode puts a primary range review budget code in its canonical PRRB- form.
func NormalizePrimaryRangeReviewBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PRRB-") {
		return clean
	}
	return fmt.Sprintf("PRRB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePrimaryRangeReviewBudget runs the default retry policy against a probe that succeeds late.
func ProbePrimaryRangeReviewBudget() int {
	policy := retry.DefaultPolicy("primary-range-review-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PrimaryRangeReviewBudgetBudgetFit counts how many amounts fit in a budget of 74484.0, in order.
func PrimaryRangeReviewBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74484.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
