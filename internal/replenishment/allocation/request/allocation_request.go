// Package request holds the allocation request records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package request

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationRequestStatus where a allocation request is in its life cycle.
type AllocationRequestStatus string

const (
	AllocationRequestStatusDraft     AllocationRequestStatus = "draft"
	AllocationRequestStatusPending   AllocationRequestStatus = "pending"
	AllocationRequestStatusActive    AllocationRequestStatus = "active"
	AllocationRequestStatusSuspended AllocationRequestStatus = "suspended"
	AllocationRequestStatusClosed    AllocationRequestStatus = "closed"
)

// AllocationRequest is one allocation request, with what the planners need to act on it.
type AllocationRequest struct {
	Code      string
	Label     string
	TaxCode   string
	Visible   bool
	ShelfCode string
	Revision  int
	Status    AllocationRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationRequest) IsTerminal() bool {
	switch a.Status {
	case AllocationRequestStatusClosed:
		return true
	}
	return false
}

func (a *AllocationRequest) CanMoveTo(next AllocationRequestStatus) bool {
	switch a.Status {
	case AllocationRequestStatusDraft:
		return next == AllocationRequestStatusActive || next == AllocationRequestStatusClosed
	case AllocationRequestStatusPending:
		return next == AllocationRequestStatusSuspended || next == AllocationRequestStatusClosed
	case AllocationRequestStatusActive:
		switch next {
		case AllocationRequestStatusSuspended:
			return true
		}
		return false
	case AllocationRequestStatusSuspended:
		return next == AllocationRequestStatusClosed
	}
	return false
}

func (a *AllocationRequest) MoveTo(next AllocationRequestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation request %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Revision += 1
	return nil
}

func (a *AllocationRequest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AllocationRequest) MeasuredValue() float64 {
	return float64(a.Revision)
}

func (a *AllocationRequest) Copy() *AllocationRequest {
	return &AllocationRequest{
		Code:      a.Code,
		Label:     a.Label,
		TaxCode:   a.TaxCode,
		Visible:   a.Visible,
		ShelfCode: a.ShelfCode,
		Revision:  a.Revision,
		Status:    a.Status,
	}
}

func (a *AllocationRequest) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationRequest starts a allocation request in status draft.
func NewAllocationRequest(code string, label string) *AllocationRequest {
	return &AllocationRequest{
		Code:      code,
		Label:     label,
		TaxCode:   "",
		Visible:   false,
		ShelfCode: "",
		Revision:  0,
		Status:    AllocationRequestStatusDraft,
	}
}

// AllocationRequestReport totals of allocation requests by label.
type AllocationRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationRequestReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationRequestReport(title string, items []*AllocationRequest, clockValue clock.Clock) *AllocationRequestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AllocationRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeAllocationRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AllocationRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
