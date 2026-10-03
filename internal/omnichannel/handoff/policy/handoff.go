// Package policy holds the handoff policy records of omnichannel's handoff work, and the rules, stores, and
// calculations around them.
package policy

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffPolicyStatus where a handoff policy is in its life cycle.
type HandoffPolicyStatus string

const (
	HandoffPolicyStatusProposed  HandoffPolicyStatus = "proposed"
	HandoffPolicyStatusApproved  HandoffPolicyStatus = "approved"
	HandoffPolicyStatusRejected  HandoffPolicyStatus = "rejected"
	HandoffPolicyStatusWithdrawn HandoffPolicyStatus = "withdrawn"
)

// HandoffPolicy is one handoff policy, with what the planners need to act on it.
type HandoffPolicy struct {
	Code       string
	Label      string
	Quantity   int
	Summary    string
	Segment    string
	VendorID   string
	Threshold  float64
	WindowDays int
	Budget     float64
	Reviewer   string
	TaxCode    string
	Status     HandoffPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffPolicy) IsTerminal() bool {
	switch h.Status {
	case HandoffPolicyStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoffPolicy) CanMoveTo(next HandoffPolicyStatus) bool {
	switch h.Status {
	case HandoffPolicyStatusProposed:
		switch next {
		case HandoffPolicyStatusApproved:
			return true
		}
		return false
	case HandoffPolicyStatusApproved:
		switch next {
		case HandoffPolicyStatusRejected:
			return true
		}
		return false
	case HandoffPolicyStatusRejected:
		switch next {
		case HandoffPolicyStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffPolicy) MoveTo(next HandoffPolicyStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff policy %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handoff policy", h.Code)
}

func (h *HandoffPolicy) ProjectedVolume() float64 {
	return math.Round((h.Threshold+float64(h.Quantity))*100) / 100
}

func (h *HandoffPolicy) Copy() *HandoffPolicy {
	return &HandoffPolicy{
		Code:       h.Code,
		Label:      h.Label,
		Quantity:   h.Quantity,
		Summary:    h.Summary,
		Segment:    h.Segment,
		VendorID:   h.VendorID,
		Threshold:  h.Threshold,
		WindowDays: h.WindowDays,
		Budget:     h.Budget,
		Reviewer:   h.Reviewer,
		TaxCode:    h.TaxCode,
		Status:     h.Status,
	}
}

func (h *HandoffPolicy) GroupKey() string {
	return text.Normalize(h.Segment)
}

// NewHandoffPolicy starts a handoff policy in status proposed.
func NewHandoffPolicy(code string, label string) *HandoffPolicy {
	return &HandoffPolicy{
		Code:       code,
		Label:      label,
		Quantity:   0,
		Summary:    "",
		Segment:    "",
		VendorID:   "",
		Threshold:  0.0,
		WindowDays: 0,
		Budget:     0.0,
		Reviewer:   "",
		TaxCode:    "",
		Status:     HandoffPolicyStatusProposed,
	}
}
