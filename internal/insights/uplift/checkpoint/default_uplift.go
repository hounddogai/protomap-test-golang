package checkpoint

import (
	"fmt"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultUpliftPolicyStatus where a default uplift policy is in its life cycle.
type DefaultUpliftPolicyStatus string

const (
	DefaultUpliftPolicyStatusRequested DefaultUpliftPolicyStatus = "requested"
	DefaultUpliftPolicyStatusGranted   DefaultUpliftPolicyStatus = "granted"
	DefaultUpliftPolicyStatusRevoked   DefaultUpliftPolicyStatus = "revoked"
	DefaultUpliftPolicyStatusExpired   DefaultUpliftPolicyStatus = "expired"
)

// DefaultUpliftPolicy is a default uplift policy. Its code is unique within a tenant.
type DefaultUpliftPolicy struct {
	Code     string
	Label    string
	Currency string
	SKU      string
	Quantity int
	Status   DefaultUpliftPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultUpliftPolicy) IsTerminal() bool {
	switch d.Status {
	case DefaultUpliftPolicyStatusExpired:
		return true
	}
	return false
}

func (d *DefaultUpliftPolicy) CanMoveTo(next DefaultUpliftPolicyStatus) bool {
	switch d.Status {
	case DefaultUpliftPolicyStatusRequested:
		return next == DefaultUpliftPolicyStatusRevoked
	case DefaultUpliftPolicyStatusGranted:
		return next == DefaultUpliftPolicyStatusExpired
	case DefaultUpliftPolicyStatusRevoked:
		return next == DefaultUpliftPolicyStatusExpired
	}
	return false
}

func (d *DefaultUpliftPolicy) MoveTo(next DefaultUpliftPolicyStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default uplift policy %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultUpliftPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default uplift policy", d.Code)
}

func (d *DefaultUpliftPolicy) MeasuredValue() float64 {
	return float64(d.Quantity)
}

func (d *DefaultUpliftPolicy) Copy() *DefaultUpliftPolicy {
	return &DefaultUpliftPolicy{
		Code:     d.Code,
		Label:    d.Label,
		Currency: d.Currency,
		SKU:      d.SKU,
		Quantity: d.Quantity,
		Status:   d.Status,
	}
}

func (d *DefaultUpliftPolicy) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultUpliftPolicy starts a default uplift policy in status requested.
func NewDefaultUpliftPolicy(code string, label string) *DefaultUpliftPolicy {
	return &DefaultUpliftPolicy{
		Code:     code,
		Label:    label,
		Currency: "",
		SKU:      "",
		Quantity: 0,
		Status:   DefaultUpliftPolicyStatusRequested,
	}
}
