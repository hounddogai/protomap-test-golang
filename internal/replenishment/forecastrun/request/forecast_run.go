package request

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunPolicyStatus where a forecast run policy is in its life cycle.
type ForecastRunPolicyStatus string

const (
	ForecastRunPolicyStatusOpen     ForecastRunPolicyStatus = "open"
	ForecastRunPolicyStatusInReview ForecastRunPolicyStatus = "in_review"
	ForecastRunPolicyStatusResolved ForecastRunPolicyStatus = "resolved"
	ForecastRunPolicyStatusReopened ForecastRunPolicyStatus = "reopened"
	ForecastRunPolicyStatusArchived ForecastRunPolicyStatus = "archived"
)

// ForecastRunPolicy is one forecast run policy, with what the planners need to act on it.
type ForecastRunPolicy struct {
	Code         string
	Name         string
	StoreID      string
	Capacity     int
	Aisle        string
	UpdatedAt    int
	DiscountRate float64
	Category     string
	Archived     bool
	Phone        string
	Discount     float64
	Status       ForecastRunPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunPolicy) IsTerminal() bool {
	switch f.Status {
	case ForecastRunPolicyStatusArchived:
		return true
	}
	return false
}

func (f *ForecastRunPolicy) CanMoveTo(next ForecastRunPolicyStatus) bool {
	switch f.Status {
	case ForecastRunPolicyStatusOpen:
		return next == ForecastRunPolicyStatusInReview || next == ForecastRunPolicyStatusResolved
	case ForecastRunPolicyStatusInReview:
		switch next {
		case ForecastRunPolicyStatusReopened:
			return true
		}
		return false
	case ForecastRunPolicyStatusResolved:
		switch next {
		case ForecastRunPolicyStatusReopened, ForecastRunPolicyStatusArchived:
			return true
		}
		return false
	case ForecastRunPolicyStatusReopened:
		return next == ForecastRunPolicyStatusArchived
	}
	return false
}

func (f *ForecastRunPolicy) MoveTo(next ForecastRunPolicyStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run policy %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunPolicy) Label() string {
	return fmt.Sprintf("%v %v", "forecast run policy", f.Code)
}

func (f *ForecastRunPolicy) ProjectedTotal() float64 {
	return math.Round((f.Discount+f.DiscountRate)*100) / 100
}

func (f *ForecastRunPolicy) Copy() *ForecastRunPolicy {
	return &ForecastRunPolicy{
		Code:         f.Code,
		Name:         f.Name,
		StoreID:      f.StoreID,
		Capacity:     f.Capacity,
		Aisle:        f.Aisle,
		UpdatedAt:    f.UpdatedAt,
		DiscountRate: f.DiscountRate,
		Category:     f.Category,
		Archived:     f.Archived,
		Phone:        f.Phone,
		Discount:     f.Discount,
		Status:       f.Status,
	}
}

func (f *ForecastRunPolicy) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewForecastRunPolicy starts a forecast run policy in status open.
func NewForecastRunPolicy(code string, name string) *ForecastRunPolicy {
	return &ForecastRunPolicy{
		Code:         code,
		Name:         name,
		StoreID:      "",
		Capacity:     0,
		Aisle:        "",
		UpdatedAt:    0,
		DiscountRate: 0.0,
		Category:     "",
		Archived:     false,
		Phone:        "",
		Discount:     0.0,
		Status:       ForecastRunPolicyStatusOpen,
	}
}
