package plan

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationPolicyStatus where a localization policy is in its life cycle.
type LocalizationPolicyStatus string

const (
	LocalizationPolicyStatusOpen     LocalizationPolicyStatus = "open"
	LocalizationPolicyStatusInReview LocalizationPolicyStatus = "in_review"
	LocalizationPolicyStatusResolved LocalizationPolicyStatus = "resolved"
	LocalizationPolicyStatusReopened LocalizationPolicyStatus = "reopened"
	LocalizationPolicyStatusArchived LocalizationPolicyStatus = "archived"
)

// LocalizationPolicy is a localization policy. Its code is unique within a tenant.
type LocalizationPolicy struct {
	Code        string
	Label       string
	Segment     string
	Title       string
	ExternalRef string
	BatchSize   int
	ShelfCode   string
	FloorValue  float64
	Status      LocalizationPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationPolicy) IsTerminal() bool {
	switch l.Status {
	case LocalizationPolicyStatusArchived:
		return true
	}
	return false
}

func (l *LocalizationPolicy) CanMoveTo(next LocalizationPolicyStatus) bool {
	switch l.Status {
	case LocalizationPolicyStatusOpen:
		return next == LocalizationPolicyStatusResolved || next == LocalizationPolicyStatusArchived
	case LocalizationPolicyStatusInReview:
		return next == LocalizationPolicyStatusReopened
	case LocalizationPolicyStatusResolved:
		return next == LocalizationPolicyStatusArchived
	case LocalizationPolicyStatusReopened:
		return next == LocalizationPolicyStatusArchived
	}
	return false
}

func (l *LocalizationPolicy) MoveTo(next LocalizationPolicyStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization policy %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *LocalizationPolicy) AdjustedTotal() float64 {
	return math.Round((l.FloorValue-float64(l.BatchSize))*100) / 100
}

func (l *LocalizationPolicy) Copy() *LocalizationPolicy {
	return &LocalizationPolicy{
		Code:        l.Code,
		Label:       l.Label,
		Segment:     l.Segment,
		Title:       l.Title,
		ExternalRef: l.ExternalRef,
		BatchSize:   l.BatchSize,
		ShelfCode:   l.ShelfCode,
		FloorValue:  l.FloorValue,
		Status:      l.Status,
	}
}

func (l *LocalizationPolicy) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLocalizationPolicy starts a localization policy in status open.
func NewLocalizationPolicy(code string, label string) *LocalizationPolicy {
	return &LocalizationPolicy{
		Code:        code,
		Label:       label,
		Segment:     "",
		Title:       "",
		ExternalRef: "",
		BatchSize:   0,
		ShelfCode:   "",
		FloorValue:  0.0,
		Status:      LocalizationPolicyStatusOpen,
	}
}
