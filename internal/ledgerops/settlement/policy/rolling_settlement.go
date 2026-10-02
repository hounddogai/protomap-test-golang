// Package policy holds the rolling settlement policy records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingSettlementPolicyStatus where a rolling settlement policy is in its life cycle.
type RollingSettlementPolicyStatus string

const (
	RollingSettlementPolicyStatusOpen     RollingSettlementPolicyStatus = "open"
	RollingSettlementPolicyStatusInReview RollingSettlementPolicyStatus = "in_review"
	RollingSettlementPolicyStatusResolved RollingSettlementPolicyStatus = "resolved"
	RollingSettlementPolicyStatusReopened RollingSettlementPolicyStatus = "reopened"
	RollingSettlementPolicyStatusArchived RollingSettlementPolicyStatus = "archived"
)

// RollingSettlementPolicy is one rolling settlement policy, with what the planners need to act on it.
type RollingSettlementPolicy struct {
	Code     string
	Name     string
	Limit    int
	Version  int
	Locale   string
	Category string
	Currency string
	Priority int
	Status   RollingSettlementPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingSettlementPolicy) IsTerminal() bool {
	switch r.Status {
	case RollingSettlementPolicyStatusArchived:
		return true
	}
	return false
}

func (r *RollingSettlementPolicy) CanMoveTo(next RollingSettlementPolicyStatus) bool {
	switch r.Status {
	case RollingSettlementPolicyStatusOpen:
		switch next {
		case RollingSettlementPolicyStatusArchived:
			return true
		}
		return false
	case RollingSettlementPolicyStatusInReview:
		return next == RollingSettlementPolicyStatusResolved
	case RollingSettlementPolicyStatusResolved:
		return next == RollingSettlementPolicyStatusReopened
	case RollingSettlementPolicyStatusReopened:
		switch next {
		case RollingSettlementPolicyStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RollingSettlementPolicy) MoveTo(next RollingSettlementPolicyStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling settlement policy %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RollingSettlementPolicy) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingSettlementPolicy) NetTotal() float64 {
	return math.Round((float64(r.Limit)+float64(r.Version))*100) / 100
}

func (r *RollingSettlementPolicy) Copy() *RollingSettlementPolicy {
	return &RollingSettlementPolicy{
		Code:     r.Code,
		Name:     r.Name,
		Limit:    r.Limit,
		Version:  r.Version,
		Locale:   r.Locale,
		Category: r.Category,
		Currency: r.Currency,
		Priority: r.Priority,
		Status:   r.Status,
	}
}

func (r *RollingSettlementPolicy) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRollingSettlementPolicy starts a rolling settlement policy in status open.
func NewRollingSettlementPolicy(code string, name string) *RollingSettlementPolicy {
	return &RollingSettlementPolicy{
		Code:     code,
		Name:     name,
		Limit:    0,
		Version:  0,
		Locale:   "",
		Category: "",
		Currency: "",
		Priority: 0,
		Status:   RollingSettlementPolicyStatusOpen,
	}
}
