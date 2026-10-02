package review

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryLocalizationPolicyStatus where a primary localization policy is in its life cycle.
type PrimaryLocalizationPolicyStatus string

const (
	PrimaryLocalizationPolicyStatusCreated   PrimaryLocalizationPolicyStatus = "created"
	PrimaryLocalizationPolicyStatusValidated PrimaryLocalizationPolicyStatus = "validated"
	PrimaryLocalizationPolicyStatusPublished PrimaryLocalizationPolicyStatus = "published"
	PrimaryLocalizationPolicyStatusRetired   PrimaryLocalizationPolicyStatus = "retired"
)

// PrimaryLocalizationPolicy is one primary localization policy, with what the planners need to act on it.
type PrimaryLocalizationPolicy struct {
	Code     string
	Title    string
	Cost     float64
	Discount float64
	Category string
	Attempts int
	Maximum  float64
	Visible  bool
	Notes    string
	Status   PrimaryLocalizationPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryLocalizationPolicy) IsTerminal() bool {
	switch p.Status {
	case PrimaryLocalizationPolicyStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryLocalizationPolicy) CanMoveTo(next PrimaryLocalizationPolicyStatus) bool {
	switch p.Status {
	case PrimaryLocalizationPolicyStatusCreated:
		switch next {
		case PrimaryLocalizationPolicyStatusValidated, PrimaryLocalizationPolicyStatusRetired:
			return true
		}
		return false
	case PrimaryLocalizationPolicyStatusValidated:
		return next == PrimaryLocalizationPolicyStatusPublished || next == PrimaryLocalizationPolicyStatusRetired
	case PrimaryLocalizationPolicyStatusPublished:
		switch next {
		case PrimaryLocalizationPolicyStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryLocalizationPolicy) MoveTo(next PrimaryLocalizationPolicyStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary localization policy %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryLocalizationPolicy) Label() string {
	return fmt.Sprintf("%v %v", "primary localization policy", p.Code)
}

func (p *PrimaryLocalizationPolicy) EffectiveValue() float64 {
	return math.Round((float64(p.Attempts)+p.Discount)*100) / 100
}

func (p *PrimaryLocalizationPolicy) Copy() *PrimaryLocalizationPolicy {
	return &PrimaryLocalizationPolicy{
		Code:     p.Code,
		Title:    p.Title,
		Cost:     p.Cost,
		Discount: p.Discount,
		Category: p.Category,
		Attempts: p.Attempts,
		Maximum:  p.Maximum,
		Visible:  p.Visible,
		Notes:    p.Notes,
		Status:   p.Status,
	}
}

func (p *PrimaryLocalizationPolicy) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPrimaryLocalizationPolicy starts a primary localization policy in status created.
func NewPrimaryLocalizationPolicy(code string, title string) *PrimaryLocalizationPolicy {
	return &PrimaryLocalizationPolicy{
		Code:     code,
		Title:    title,
		Cost:     0.0,
		Discount: 0.0,
		Category: "",
		Attempts: 0,
		Maximum:  0.0,
		Visible:  false,
		Notes:    "",
		Status:   PrimaryLocalizationPolicyStatusCreated,
	}
}
