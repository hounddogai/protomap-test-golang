package overrideitem

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputePolicyStatus where a dispute policy is in its life cycle.
type DisputePolicyStatus string

const (
	DisputePolicyStatusRequested DisputePolicyStatus = "requested"
	DisputePolicyStatusGranted   DisputePolicyStatus = "granted"
	DisputePolicyStatusRevoked   DisputePolicyStatus = "revoked"
	DisputePolicyStatusExpired   DisputePolicyStatus = "expired"
)

// DisputePolicy is the record of a dispute policy and its current status.
type DisputePolicy struct {
	Code         string
	Name         string
	Attempts     int
	Sequence     int
	SKU          string
	Limit        int
	Region       string
	Notes        string
	ContactEmail string
	Phone        string
	Status       DisputePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputePolicy) IsTerminal() bool {
	switch d.Status {
	case DisputePolicyStatusExpired:
		return true
	}
	return false
}

func (d *DisputePolicy) CanMoveTo(next DisputePolicyStatus) bool {
	switch d.Status {
	case DisputePolicyStatusRequested:
		switch next {
		case DisputePolicyStatusGranted, DisputePolicyStatusRevoked:
			return true
		}
		return false
	case DisputePolicyStatusGranted:
		switch next {
		case DisputePolicyStatusRevoked, DisputePolicyStatusExpired:
			return true
		}
		return false
	case DisputePolicyStatusRevoked:
		return next == DisputePolicyStatusExpired
	}
	return false
}

func (d *DisputePolicy) MoveTo(next DisputePolicyStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute policy %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputePolicy) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Name)
}

func (d *DisputePolicy) AdjustedVolume() float64 {
	return math.Round((float64(d.Attempts)-float64(d.Sequence))*100) / 100
}

func (d *DisputePolicy) Copy() *DisputePolicy {
	return &DisputePolicy{
		Code:         d.Code,
		Name:         d.Name,
		Attempts:     d.Attempts,
		Sequence:     d.Sequence,
		SKU:          d.SKU,
		Limit:        d.Limit,
		Region:       d.Region,
		Notes:        d.Notes,
		ContactEmail: d.ContactEmail,
		Phone:        d.Phone,
		Status:       d.Status,
	}
}

func (d *DisputePolicy) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDisputePolicy starts a dispute policy in status requested.
func NewDisputePolicy(code string, name string) *DisputePolicy {
	return &DisputePolicy{
		Code:         code,
		Name:         name,
		Attempts:     0,
		Sequence:     0,
		SKU:          "",
		Limit:        0,
		Region:       "",
		Notes:        "",
		ContactEmail: "",
		Phone:        "",
		Status:       DisputePolicyStatusRequested,
	}
}
