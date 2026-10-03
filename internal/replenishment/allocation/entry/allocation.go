package entry

import (
	"fmt"
	"math"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationPolicyStatus where a allocation policy is in its life cycle.
type AllocationPolicyStatus string

const (
	AllocationPolicyStatusRequested AllocationPolicyStatus = "requested"
	AllocationPolicyStatusGranted   AllocationPolicyStatus = "granted"
	AllocationPolicyStatusRevoked   AllocationPolicyStatus = "revoked"
	AllocationPolicyStatusExpired   AllocationPolicyStatus = "expired"
)

// AllocationPolicy is the record of a allocation policy and its current status.
type AllocationPolicy struct {
	Code         string
	Title        string
	PackSize     int
	Notes        string
	Capacity     int
	Discount     float64
	ReorderPoint int
	Locale       string
	Checksum     string
	TaxCode      string
	Source       string
	Status       AllocationPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationPolicy) IsTerminal() bool {
	switch a.Status {
	case AllocationPolicyStatusExpired:
		return true
	}
	return false
}

func (a *AllocationPolicy) CanMoveTo(next AllocationPolicyStatus) bool {
	switch a.Status {
	case AllocationPolicyStatusRequested:
		switch next {
		case AllocationPolicyStatusExpired:
			return true
		}
		return false
	case AllocationPolicyStatusGranted:
		switch next {
		case AllocationPolicyStatusRevoked:
			return true
		}
		return false
	case AllocationPolicyStatusRevoked:
		switch next {
		case AllocationPolicyStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationPolicy) MoveTo(next AllocationPolicyStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation policy %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationPolicy) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AllocationPolicy) WeightedExposure() float64 {
	return math.Round((float64(a.ReorderPoint)+float64(a.PackSize))*100) / 100
}

func (a *AllocationPolicy) Copy() *AllocationPolicy {
	return &AllocationPolicy{
		Code:         a.Code,
		Title:        a.Title,
		PackSize:     a.PackSize,
		Notes:        a.Notes,
		Capacity:     a.Capacity,
		Discount:     a.Discount,
		ReorderPoint: a.ReorderPoint,
		Locale:       a.Locale,
		Checksum:     a.Checksum,
		TaxCode:      a.TaxCode,
		Source:       a.Source,
		Status:       a.Status,
	}
}

func (a *AllocationPolicy) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAllocationPolicy starts a allocation policy in status requested.
func NewAllocationPolicy(code string, title string) *AllocationPolicy {
	return &AllocationPolicy{
		Code:         code,
		Title:        title,
		PackSize:     0,
		Notes:        "",
		Capacity:     0,
		Discount:     0.0,
		ReorderPoint: 0,
		Locale:       "",
		Checksum:     "",
		TaxCode:      "",
		Source:       "",
		Status:       AllocationPolicyStatusRequested,
	}
}
