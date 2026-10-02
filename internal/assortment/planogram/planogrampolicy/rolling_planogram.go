// Package planogrampolicy holds the rolling planogram policy records of assortment's planogram work, and the
// rules, stores, and calculations around them.
package planogrampolicy

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingPlanogramPolicyStatus where a rolling planogram policy is in its life cycle.
type RollingPlanogramPolicyStatus string

const (
	RollingPlanogramPolicyStatusNew     RollingPlanogramPolicyStatus = "new"
	RollingPlanogramPolicyStatusQueued  RollingPlanogramPolicyStatus = "queued"
	RollingPlanogramPolicyStatusRunning RollingPlanogramPolicyStatus = "running"
	RollingPlanogramPolicyStatusDone    RollingPlanogramPolicyStatus = "done"
	RollingPlanogramPolicyStatusFailed  RollingPlanogramPolicyStatus = "failed"
)

// RollingPlanogramPolicy is a rolling planogram policy as the planogram team keeps it.
type RollingPlanogramPolicy struct {
	Code       string
	Name       string
	Approved   bool
	CreatedAt  int
	Channel    string
	Checksum   string
	MarginRate float64
	Ceiling    float64
	StoreID    string
	ShelfCode  string
	Title      string
	Status     RollingPlanogramPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingPlanogramPolicy) IsTerminal() bool {
	switch r.Status {
	case RollingPlanogramPolicyStatusFailed:
		return true
	}
	return false
}

func (r *RollingPlanogramPolicy) CanMoveTo(next RollingPlanogramPolicyStatus) bool {
	switch r.Status {
	case RollingPlanogramPolicyStatusNew:
		switch next {
		case RollingPlanogramPolicyStatusQueued, RollingPlanogramPolicyStatusDone:
			return true
		}
		return false
	case RollingPlanogramPolicyStatusQueued:
		switch next {
		case RollingPlanogramPolicyStatusFailed:
			return true
		}
		return false
	case RollingPlanogramPolicyStatusRunning:
		return next == RollingPlanogramPolicyStatusDone || next == RollingPlanogramPolicyStatusFailed
	case RollingPlanogramPolicyStatusDone:
		switch next {
		case RollingPlanogramPolicyStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingPlanogramPolicy) MoveTo(next RollingPlanogramPolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling planogram policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RollingPlanogramPolicy) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingPlanogramPolicy) NetTotal() float64 {
	return math.Round((r.MarginRate-r.Ceiling)*100) / 100
}

func (r *RollingPlanogramPolicy) Copy() *RollingPlanogramPolicy {
	return &RollingPlanogramPolicy{
		Code:       r.Code,
		Name:       r.Name,
		Approved:   r.Approved,
		CreatedAt:  r.CreatedAt,
		Channel:    r.Channel,
		Checksum:   r.Checksum,
		MarginRate: r.MarginRate,
		Ceiling:    r.Ceiling,
		StoreID:    r.StoreID,
		ShelfCode:  r.ShelfCode,
		Title:      r.Title,
		Status:     r.Status,
	}
}

func (r *RollingPlanogramPolicy) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingPlanogramPolicy starts a rolling planogram policy in status new.
func NewRollingPlanogramPolicy(code string, name string) *RollingPlanogramPolicy {
	return &RollingPlanogramPolicy{
		Code:       code,
		Name:       name,
		Approved:   false,
		CreatedAt:  0,
		Channel:    "",
		Checksum:   "",
		MarginRate: 0.0,
		Ceiling:    0.0,
		StoreID:    "",
		ShelfCode:  "",
		Title:      "",
		Status:     RollingPlanogramPolicyStatusNew,
	}
}
