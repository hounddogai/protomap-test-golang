package bundle

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingPolicyStatus where a onboarding policy is in its life cycle.
type OnboardingPolicyStatus string

const (
	OnboardingPolicyStatusDraft     OnboardingPolicyStatus = "draft"
	OnboardingPolicyStatusPending   OnboardingPolicyStatus = "pending"
	OnboardingPolicyStatusActive    OnboardingPolicyStatus = "active"
	OnboardingPolicyStatusSuspended OnboardingPolicyStatus = "suspended"
	OnboardingPolicyStatusClosed    OnboardingPolicyStatus = "closed"
)

// OnboardingPolicy is the record of a onboarding policy and its current status.
type OnboardingPolicy struct {
	Code     string
	Name     string
	Ratio    float64
	PackSize int
	Region   string
	Segment  string
	TaxCode  string
	Status   OnboardingPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingPolicy) IsTerminal() bool {
	switch o.Status {
	case OnboardingPolicyStatusClosed:
		return true
	}
	return false
}

func (o *OnboardingPolicy) CanMoveTo(next OnboardingPolicyStatus) bool {
	switch o.Status {
	case OnboardingPolicyStatusDraft:
		return next == OnboardingPolicyStatusSuspended || next == OnboardingPolicyStatusClosed
	case OnboardingPolicyStatusPending:
		switch next {
		case OnboardingPolicyStatusActive, OnboardingPolicyStatusClosed:
			return true
		}
		return false
	case OnboardingPolicyStatusActive:
		switch next {
		case OnboardingPolicyStatusSuspended, OnboardingPolicyStatusClosed:
			return true
		}
		return false
	case OnboardingPolicyStatusSuspended:
		return next == OnboardingPolicyStatusClosed
	}
	return false
}

func (o *OnboardingPolicy) MoveTo(next OnboardingPolicyStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding policy %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingPolicy) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Name)
}

func (o *OnboardingPolicy) AdjustedLoad() float64 {
	return math.Round((float64(o.PackSize)-o.Ratio)*100) / 100
}

func (o *OnboardingPolicy) Copy() *OnboardingPolicy {
	return &OnboardingPolicy{
		Code:     o.Code,
		Name:     o.Name,
		Ratio:    o.Ratio,
		PackSize: o.PackSize,
		Region:   o.Region,
		Segment:  o.Segment,
		TaxCode:  o.TaxCode,
		Status:   o.Status,
	}
}

func (o *OnboardingPolicy) GroupKey() string {
	return text.Normalize(o.Region)
}

// NewOnboardingPolicy starts a onboarding policy in status draft.
func NewOnboardingPolicy(code string, name string) *OnboardingPolicy {
	return &OnboardingPolicy{
		Code:     code,
		Name:     name,
		Ratio:    0.0,
		PackSize: 0,
		Region:   "",
		Segment:  "",
		TaxCode:  "",
		Status:   OnboardingPolicyStatusDraft,
	}
}
