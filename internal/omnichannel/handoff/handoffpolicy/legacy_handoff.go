// Package handoffpolicy holds the legacy handoff policy records of omnichannel's handoff work, and the rules,
// stores, and calculations around them.
package handoffpolicy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyHandoffPolicyStatus where a legacy handoff policy is in its life cycle.
type LegacyHandoffPolicyStatus string

const (
	LegacyHandoffPolicyStatusProposed  LegacyHandoffPolicyStatus = "proposed"
	LegacyHandoffPolicyStatusApproved  LegacyHandoffPolicyStatus = "approved"
	LegacyHandoffPolicyStatusRejected  LegacyHandoffPolicyStatus = "rejected"
	LegacyHandoffPolicyStatusWithdrawn LegacyHandoffPolicyStatus = "withdrawn"
)

// LegacyHandoffPolicy is one legacy handoff policy, with what the planners need to act on it.
type LegacyHandoffPolicy struct {
	Code         string
	Label        string
	Approved     bool
	Discount     float64
	Limit        int
	GraceDays    int
	Channel      string
	Timezone     string
	Region       string
	LeadTimeDays int
	Status       LegacyHandoffPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyHandoffPolicy) IsTerminal() bool {
	switch l.Status {
	case LegacyHandoffPolicyStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyHandoffPolicy) CanMoveTo(next LegacyHandoffPolicyStatus) bool {
	switch l.Status {
	case LegacyHandoffPolicyStatusProposed:
		switch next {
		case LegacyHandoffPolicyStatusApproved, LegacyHandoffPolicyStatusRejected:
			return true
		}
		return false
	case LegacyHandoffPolicyStatusApproved:
		switch next {
		case LegacyHandoffPolicyStatusRejected, LegacyHandoffPolicyStatusWithdrawn:
			return true
		}
		return false
	case LegacyHandoffPolicyStatusRejected:
		switch next {
		case LegacyHandoffPolicyStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyHandoffPolicy) MoveTo(next LegacyHandoffPolicyStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy handoff policy %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyHandoffPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LegacyHandoffPolicy) WeightedTotal() float64 {
	return math.Round((float64(l.LeadTimeDays)-float64(l.Limit))*100) / 100
}

func (l *LegacyHandoffPolicy) Copy() *LegacyHandoffPolicy {
	return &LegacyHandoffPolicy{
		Code:         l.Code,
		Label:        l.Label,
		Approved:     l.Approved,
		Discount:     l.Discount,
		Limit:        l.Limit,
		GraceDays:    l.GraceDays,
		Channel:      l.Channel,
		Timezone:     l.Timezone,
		Region:       l.Region,
		LeadTimeDays: l.LeadTimeDays,
		Status:       l.Status,
	}
}

func (l *LegacyHandoffPolicy) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyHandoffPolicy starts a legacy handoff policy in status proposed.
func NewLegacyHandoffPolicy(code string, label string) *LegacyHandoffPolicy {
	return &LegacyHandoffPolicy{
		Code:         code,
		Label:        label,
		Approved:     false,
		Discount:     0.0,
		Limit:        0,
		GraceDays:    0,
		Channel:      "",
		Timezone:     "",
		Region:       "",
		LeadTimeDays: 0,
		Status:       LegacyHandoffPolicyStatusProposed,
	}
}
