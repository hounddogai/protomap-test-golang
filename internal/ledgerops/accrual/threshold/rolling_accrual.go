package threshold

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingAccrualPolicyStatus where a rolling accrual policy is in its life cycle.
type RollingAccrualPolicyStatus string

const (
	RollingAccrualPolicyStatusCreated   RollingAccrualPolicyStatus = "created"
	RollingAccrualPolicyStatusValidated RollingAccrualPolicyStatus = "validated"
	RollingAccrualPolicyStatusPublished RollingAccrualPolicyStatus = "published"
	RollingAccrualPolicyStatusRetired   RollingAccrualPolicyStatus = "retired"
)

// RollingAccrualPolicy is a rolling accrual policy as the accrual team keeps it.
type RollingAccrualPolicy struct {
	Code      string
	Title     string
	Category  string
	PromoCode string
	ExpiresAt int
	Channel   string
	Region    string
	StoreID   string
	UnitPrice float64
	Reviewer  string
	Visible   bool
	Status    RollingAccrualPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingAccrualPolicy) IsTerminal() bool {
	switch r.Status {
	case RollingAccrualPolicyStatusRetired:
		return true
	}
	return false
}

func (r *RollingAccrualPolicy) CanMoveTo(next RollingAccrualPolicyStatus) bool {
	switch r.Status {
	case RollingAccrualPolicyStatusCreated:
		return next == RollingAccrualPolicyStatusValidated || next == RollingAccrualPolicyStatusPublished
	case RollingAccrualPolicyStatusValidated:
		switch next {
		case RollingAccrualPolicyStatusPublished, RollingAccrualPolicyStatusRetired:
			return true
		}
		return false
	case RollingAccrualPolicyStatusPublished:
		return next == RollingAccrualPolicyStatusRetired
	}
	return false
}

func (r *RollingAccrualPolicy) MoveTo(next RollingAccrualPolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling accrual policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingAccrualPolicy) Label() string {
	return fmt.Sprintf("%v %v", "rolling accrual policy", r.Code)
}

func (r *RollingAccrualPolicy) EffectiveValue() float64 {
	return math.Round(r.UnitPrice*float64(r.ExpiresAt)*100) / 100
}

func (r *RollingAccrualPolicy) Copy() *RollingAccrualPolicy {
	return &RollingAccrualPolicy{
		Code:      r.Code,
		Title:     r.Title,
		Category:  r.Category,
		PromoCode: r.PromoCode,
		ExpiresAt: r.ExpiresAt,
		Channel:   r.Channel,
		Region:    r.Region,
		StoreID:   r.StoreID,
		UnitPrice: r.UnitPrice,
		Reviewer:  r.Reviewer,
		Visible:   r.Visible,
		Status:    r.Status,
	}
}

func (r *RollingAccrualPolicy) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRollingAccrualPolicy starts a rolling accrual policy in status created.
func NewRollingAccrualPolicy(code string, title string) *RollingAccrualPolicy {
	return &RollingAccrualPolicy{
		Code:      code,
		Title:     title,
		Category:  "",
		PromoCode: "",
		ExpiresAt: 0,
		Channel:   "",
		Region:    "",
		StoreID:   "",
		UnitPrice: 0.0,
		Reviewer:  "",
		Visible:   false,
		Status:    RollingAccrualPolicyStatusCreated,
	}
}
