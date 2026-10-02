// Package profile holds the allocation profile records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package profile

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationProfileStatus where a allocation profile is in its life cycle.
type AllocationProfileStatus string

const (
	AllocationProfileStatusDraft     AllocationProfileStatus = "draft"
	AllocationProfileStatusPending   AllocationProfileStatus = "pending"
	AllocationProfileStatusActive    AllocationProfileStatus = "active"
	AllocationProfileStatusSuspended AllocationProfileStatus = "suspended"
	AllocationProfileStatusClosed    AllocationProfileStatus = "closed"
)

// AllocationProfile is the record of a allocation profile and its current status.
type AllocationProfile struct {
	Code      string
	Name      string
	BatchSize int
	Visible   bool
	Notes     string
	Label     string
	Country   string
	Status    AllocationProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationProfile) IsTerminal() bool {
	switch a.Status {
	case AllocationProfileStatusClosed:
		return true
	}
	return false
}

func (a *AllocationProfile) CanMoveTo(next AllocationProfileStatus) bool {
	switch a.Status {
	case AllocationProfileStatusDraft:
		switch next {
		case AllocationProfileStatusPending, AllocationProfileStatusClosed:
			return true
		}
		return false
	case AllocationProfileStatusPending:
		switch next {
		case AllocationProfileStatusSuspended, AllocationProfileStatusClosed:
			return true
		}
		return false
	case AllocationProfileStatusActive:
		return next == AllocationProfileStatusClosed
	case AllocationProfileStatusSuspended:
		return next == AllocationProfileStatusClosed
	}
	return false
}

func (a *AllocationProfile) MoveTo(next AllocationProfileStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation profile %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationProfile) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "allocation profile", a.Code)
}

func (a *AllocationProfile) MeasuredValue() float64 {
	return float64(a.BatchSize)
}

func (a *AllocationProfile) Copy() *AllocationProfile {
	return &AllocationProfile{
		Code:      a.Code,
		Name:      a.Name,
		BatchSize: a.BatchSize,
		Visible:   a.Visible,
		Notes:     a.Notes,
		Label:     a.Label,
		Country:   a.Country,
		Status:    a.Status,
	}
}

func (a *AllocationProfile) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAllocationProfile starts a allocation profile in status draft.
func NewAllocationProfile(code string, name string) *AllocationProfile {
	return &AllocationProfile{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Visible:   false,
		Notes:     "",
		Label:     "",
		Country:   "",
		Status:    AllocationProfileStatusDraft,
	}
}

// AllocationProfileRule is a rule a allocation profile must pass. Check returns its problems, or none.
type AllocationProfileRule interface {
	Check(item *AllocationProfile) []string
}

type AllocationProfileVisibleGuardRule struct {
	Limit int
}

var _ AllocationProfileRule = (*AllocationProfileVisibleGuardRule)(nil)

func (a *AllocationProfileVisibleGuardRule) Check(item *AllocationProfile) []string {
	if item.Visible && item.BatchSize > a.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while visible", item.BatchSize, a.Limit)}
	}
	return []string{}
}

type AllocationProfileLabelLengthRule struct {
	MaxLength int
}

var _ AllocationProfileRule = (*AllocationProfileLabelLengthRule)(nil)

func (a *AllocationProfileLabelLengthRule) Check(item *AllocationProfile) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationProfileNotesLengthRule struct {
	MaxLength int
}

var _ AllocationProfileRule = (*AllocationProfileNotesLengthRule)(nil)

func (a *AllocationProfileNotesLengthRule) Check(item *AllocationProfile) []string {
	size := len(item.Notes)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationProfileRequiredNameRule struct {
	Message string
}

var _ AllocationProfileRule = (*AllocationProfileRequiredNameRule)(nil)

func (a *AllocationProfileRequiredNameRule) Check(item *AllocationProfile) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationProfileValidator runs every rule of a allocation profile.
type AllocationProfileValidator struct {
	Rules []AllocationProfileRule
}

func (a *AllocationProfileValidator) Validate(item *AllocationProfile) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationProfileValidator) RequireValid(item *AllocationProfile) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationProfileValidator) ValidateAll(items []*AllocationProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationProfileValidator() *AllocationProfileValidator {
	return &AllocationProfileValidator{
		Rules: []AllocationProfileRule{
			&AllocationProfileVisibleGuardRule{Limit: 32},
			&AllocationProfileLabelLengthRule{MaxLength: 64},
			&AllocationProfileNotesLengthRule{MaxLength: 1000},
			&AllocationProfileRequiredNameRule{Message: "allocation profile needs a value"},
		},
	}
}

// AllocationProfileReport totals of allocation profiles by country.
type AllocationProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationProfileReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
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

func BuildAllocationProfileReport(title string, items []*AllocationProfile, clockValue clock.Clock) *AllocationProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AllocationProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AllocationProfileBudgetFit counts how many amounts fit in a budget of 89045.0, in order.
func AllocationProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89045.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AllocationProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
