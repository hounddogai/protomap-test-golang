package digest

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketTierStatus where a basket tier is in its life cycle.
type BasketTierStatus string

const (
	BasketTierStatusIdle     BasketTierStatus = "idle"
	BasketTierStatusWarming  BasketTierStatus = "warming"
	BasketTierStatusReady    BasketTierStatus = "ready"
	BasketTierStatusDraining BasketTierStatus = "draining"
	BasketTierStatusStopped  BasketTierStatus = "stopped"
)

// BasketTier is a basket tier. Its code is unique within a tenant.
type BasketTier struct {
	Code       string
	Name       string
	Region     string
	ListPrice  float64
	Approved   bool
	Notes      string
	Threshold  float64
	Score      float64
	WindowDays int
	MarginRate float64
	Status     BasketTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketTier) IsTerminal() bool {
	switch b.Status {
	case BasketTierStatusStopped:
		return true
	}
	return false
}

func (b *BasketTier) CanMoveTo(next BasketTierStatus) bool {
	switch b.Status {
	case BasketTierStatusIdle:
		return next == BasketTierStatusReady || next == BasketTierStatusStopped
	case BasketTierStatusWarming:
		return next == BasketTierStatusReady || next == BasketTierStatusDraining
	case BasketTierStatusReady:
		return next == BasketTierStatusStopped
	case BasketTierStatusDraining:
		switch next {
		case BasketTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BasketTier) MoveTo(next BasketTierStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket tier %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketTier) Label() string {
	return fmt.Sprintf("%v %v", "basket tier", b.Code)
}

func (b *BasketTier) NetExposure() float64 {
	return math.Round((b.Score-b.Threshold)*100) / 100
}

func (b *BasketTier) Copy() *BasketTier {
	return &BasketTier{
		Code:       b.Code,
		Name:       b.Name,
		Region:     b.Region,
		ListPrice:  b.ListPrice,
		Approved:   b.Approved,
		Notes:      b.Notes,
		Threshold:  b.Threshold,
		Score:      b.Score,
		WindowDays: b.WindowDays,
		MarginRate: b.MarginRate,
		Status:     b.Status,
	}
}

func (b *BasketTier) GroupKey() string {
	return text.Normalize(b.Region)
}

// NewBasketTier starts a basket tier in status idle.
func NewBasketTier(code string, name string) *BasketTier {
	return &BasketTier{
		Code:       code,
		Name:       name,
		Region:     "",
		ListPrice:  0.0,
		Approved:   false,
		Notes:      "",
		Threshold:  0.0,
		Score:      0.0,
		WindowDays: 0,
		MarginRate: 0.0,
		Status:     BasketTierStatusIdle,
	}
}

func BasketTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeBasketTier runs the default retry policy against a probe that succeeds late.
func ProbeBasketTier() int {
	policy := retry.DefaultPolicy("basket-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
