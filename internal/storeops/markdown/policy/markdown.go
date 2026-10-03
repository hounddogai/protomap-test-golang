// Package policy holds the markdown policy records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownPolicyStatus where a markdown policy is in its life cycle.
type MarkdownPolicyStatus string

const (
	MarkdownPolicyStatusPlanned    MarkdownPolicyStatus = "planned"
	MarkdownPolicyStatusScheduled  MarkdownPolicyStatus = "scheduled"
	MarkdownPolicyStatusInProgress MarkdownPolicyStatus = "in_progress"
	MarkdownPolicyStatusCompleted  MarkdownPolicyStatus = "completed"
	MarkdownPolicyStatusCancelled  MarkdownPolicyStatus = "cancelled"
)

// MarkdownPolicy is one markdown policy, with what the planners need to act on it.
type MarkdownPolicy struct {
	Code       string
	Name       string
	Timezone   string
	Ceiling    float64
	BatchSize  int
	Region     string
	Country    string
	PromoCode  string
	WindowDays int
	Visible    bool
	Ratio      float64
	Status     MarkdownPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownPolicy) IsTerminal() bool {
	switch m.Status {
	case MarkdownPolicyStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownPolicy) CanMoveTo(next MarkdownPolicyStatus) bool {
	switch m.Status {
	case MarkdownPolicyStatusPlanned:
		return next == MarkdownPolicyStatusScheduled || next == MarkdownPolicyStatusInProgress
	case MarkdownPolicyStatusScheduled:
		switch next {
		case MarkdownPolicyStatusInProgress:
			return true
		}
		return false
	case MarkdownPolicyStatusInProgress:
		switch next {
		case MarkdownPolicyStatusCancelled:
			return true
		}
		return false
	case MarkdownPolicyStatusCompleted:
		switch next {
		case MarkdownPolicyStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownPolicy) MoveTo(next MarkdownPolicyStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown policy %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownPolicy) Label() string {
	return fmt.Sprintf("%v %v", "markdown policy", m.Code)
}

func (m *MarkdownPolicy) NetExposure() float64 {
	return math.Round((m.Ratio-float64(m.BatchSize))*100) / 100
}

func (m *MarkdownPolicy) Copy() *MarkdownPolicy {
	return &MarkdownPolicy{
		Code:       m.Code,
		Name:       m.Name,
		Timezone:   m.Timezone,
		Ceiling:    m.Ceiling,
		BatchSize:  m.BatchSize,
		Region:     m.Region,
		Country:    m.Country,
		PromoCode:  m.PromoCode,
		WindowDays: m.WindowDays,
		Visible:    m.Visible,
		Ratio:      m.Ratio,
		Status:     m.Status,
	}
}

func (m *MarkdownPolicy) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewMarkdownPolicy starts a markdown policy in status planned.
func NewMarkdownPolicy(code string, name string) *MarkdownPolicy {
	return &MarkdownPolicy{
		Code:       code,
		Name:       name,
		Timezone:   "",
		Ceiling:    0.0,
		BatchSize:  0,
		Region:     "",
		Country:    "",
		PromoCode:  "",
		WindowDays: 0,
		Visible:    false,
		Ratio:      0.0,
		Status:     MarkdownPolicyStatusPlanned,
	}
}
