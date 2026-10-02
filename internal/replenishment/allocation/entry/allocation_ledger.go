package entry

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationLedgerStatus where a allocation ledger is in its life cycle.
type AllocationLedgerStatus string

const (
	AllocationLedgerStatusOpen     AllocationLedgerStatus = "open"
	AllocationLedgerStatusInReview AllocationLedgerStatus = "in_review"
	AllocationLedgerStatusResolved AllocationLedgerStatus = "resolved"
	AllocationLedgerStatusReopened AllocationLedgerStatus = "reopened"
	AllocationLedgerStatusArchived AllocationLedgerStatus = "archived"
)

// AllocationLedger is one allocation ledger, with what the planners need to act on it.
type AllocationLedger struct {
	Code      string
	Label     string
	VendorID  string
	Active    bool
	PromoCode string
	Ceiling   float64
	Status    AllocationLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationLedger) IsTerminal() bool {
	switch a.Status {
	case AllocationLedgerStatusArchived:
		return true
	}
	return false
}

func (a *AllocationLedger) CanMoveTo(next AllocationLedgerStatus) bool {
	switch a.Status {
	case AllocationLedgerStatusOpen:
		return next == AllocationLedgerStatusInReview || next == AllocationLedgerStatusReopened
	case AllocationLedgerStatusInReview:
		switch next {
		case AllocationLedgerStatusResolved:
			return true
		}
		return false
	case AllocationLedgerStatusResolved:
		return next == AllocationLedgerStatusReopened
	case AllocationLedgerStatusReopened:
		switch next {
		case AllocationLedgerStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationLedger) MoveTo(next AllocationLedgerStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation ledger %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "allocation ledger", a.Code)
}

func (a *AllocationLedger) MeasuredValue() float64 {
	return a.Ceiling
}

func (a *AllocationLedger) Copy() *AllocationLedger {
	return &AllocationLedger{
		Code:      a.Code,
		Label:     a.Label,
		VendorID:  a.VendorID,
		Active:    a.Active,
		PromoCode: a.PromoCode,
		Ceiling:   a.Ceiling,
		Status:    a.Status,
	}
}

func (a *AllocationLedger) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationLedger starts a allocation ledger in status open.
func NewAllocationLedger(code string, label string) *AllocationLedger {
	return &AllocationLedger{
		Code:      code,
		Label:     label,
		VendorID:  "",
		Active:    false,
		PromoCode: "",
		Ceiling:   0.0,
		Status:    AllocationLedgerStatusOpen,
	}
}

func MergeAllocationLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAllocationLedgerCode puts a allocation ledger code in its canonical AL- form.
func NormalizeAllocationLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AL-") {
		return clean
	}
	return fmt.Sprintf("AL-%v", strings.ReplaceAll(clean, " ", "-"))
}
