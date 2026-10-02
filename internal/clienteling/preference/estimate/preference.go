package estimate

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferencePolicyStatus where a preference policy is in its life cycle.
type PreferencePolicyStatus string

const (
	PreferencePolicyStatusOpen     PreferencePolicyStatus = "open"
	PreferencePolicyStatusInReview PreferencePolicyStatus = "in_review"
	PreferencePolicyStatusResolved PreferencePolicyStatus = "resolved"
	PreferencePolicyStatusReopened PreferencePolicyStatus = "reopened"
	PreferencePolicyStatusArchived PreferencePolicyStatus = "archived"
)

// PreferencePolicy is a preference policy. Its code is unique within a tenant.
type PreferencePolicy struct {
	Code    string
	Label   string
	Version int
	StoreID string
	Visible bool
	Unit    string
	Source  string
	Title   string
	Status  PreferencePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferencePolicy) IsTerminal() bool {
	switch p.Status {
	case PreferencePolicyStatusArchived:
		return true
	}
	return false
}

func (p *PreferencePolicy) CanMoveTo(next PreferencePolicyStatus) bool {
	switch p.Status {
	case PreferencePolicyStatusOpen:
		switch next {
		case PreferencePolicyStatusReopened:
			return true
		}
		return false
	case PreferencePolicyStatusInReview:
		switch next {
		case PreferencePolicyStatusResolved, PreferencePolicyStatusReopened:
			return true
		}
		return false
	case PreferencePolicyStatusResolved:
		return next == PreferencePolicyStatusReopened || next == PreferencePolicyStatusArchived
	case PreferencePolicyStatusReopened:
		switch next {
		case PreferencePolicyStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PreferencePolicy) MoveTo(next PreferencePolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PreferencePolicy) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PreferencePolicy) MeasuredValue() float64 {
	return float64(p.Version)
}

func (p *PreferencePolicy) Copy() *PreferencePolicy {
	return &PreferencePolicy{
		Code:    p.Code,
		Label:   p.Label,
		Version: p.Version,
		StoreID: p.StoreID,
		Visible: p.Visible,
		Unit:    p.Unit,
		Source:  p.Source,
		Title:   p.Title,
		Status:  p.Status,
	}
}

func (p *PreferencePolicy) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPreferencePolicy starts a preference policy in status open.
func NewPreferencePolicy(code string, label string) *PreferencePolicy {
	return &PreferencePolicy{
		Code:    code,
		Label:   label,
		Version: 0,
		StoreID: "",
		Visible: false,
		Unit:    "",
		Source:  "",
		Title:   "",
		Status:  PreferencePolicyStatusOpen,
	}
}
