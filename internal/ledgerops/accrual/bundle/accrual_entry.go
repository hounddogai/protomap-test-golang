package bundle

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualEntryStatus where a accrual entry is in its life cycle.
type AccrualEntryStatus string

const (
	AccrualEntryStatusOpen     AccrualEntryStatus = "open"
	AccrualEntryStatusInReview AccrualEntryStatus = "in_review"
	AccrualEntryStatusResolved AccrualEntryStatus = "resolved"
	AccrualEntryStatusReopened AccrualEntryStatus = "reopened"
	AccrualEntryStatusArchived AccrualEntryStatus = "archived"
)

// AccrualEntry is one accrual entry, with what the planners need to act on it.
type AccrualEntry struct {
	Code     string
	Name     string
	Pinned   bool
	Currency string
	Tags     []string
	StoreID  string
	Title    string
	Score    float64
	Status   AccrualEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualEntry) IsTerminal() bool {
	switch a.Status {
	case AccrualEntryStatusArchived:
		return true
	}
	return false
}

func (a *AccrualEntry) CanMoveTo(next AccrualEntryStatus) bool {
	switch a.Status {
	case AccrualEntryStatusOpen:
		return next == AccrualEntryStatusInReview || next == AccrualEntryStatusArchived
	case AccrualEntryStatusInReview:
		return next == AccrualEntryStatusResolved
	case AccrualEntryStatusResolved:
		return next == AccrualEntryStatusReopened || next == AccrualEntryStatusArchived
	case AccrualEntryStatusReopened:
		return next == AccrualEntryStatusArchived
	}
	return false
}

func (a *AccrualEntry) MoveTo(next AccrualEntryStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual entry %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualEntry) Label() string {
	return fmt.Sprintf("%v %v", "accrual entry", a.Code)
}

func (a *AccrualEntry) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AccrualEntry) MeasuredValue() float64 {
	return a.Score
}

func (a *AccrualEntry) Copy() *AccrualEntry {
	return &AccrualEntry{
		Code:     a.Code,
		Name:     a.Name,
		Pinned:   a.Pinned,
		Currency: a.Currency,
		Tags:     a.Tags,
		StoreID:  a.StoreID,
		Title:    a.Title,
		Score:    a.Score,
		Status:   a.Status,
	}
}

func (a *AccrualEntry) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAccrualEntry starts a accrual entry in status open.
func NewAccrualEntry(code string, name string) *AccrualEntry {
	return &AccrualEntry{
		Code:     code,
		Name:     name,
		Pinned:   false,
		Currency: "",
		Tags:     []string{},
		StoreID:  "",
		Title:    "",
		Score:    0.0,
		Status:   AccrualEntryStatusOpen,
	}
}

// AccrualEntryRule is a rule a accrual entry must pass. Check returns its problems, or none.
type AccrualEntryRule interface {
	Check(item *AccrualEntry) []string
}

type AccrualEntryCodeLengthRule struct {
	MaxLength int
}

var _ AccrualEntryRule = (*AccrualEntryCodeLengthRule)(nil)

func (a *AccrualEntryCodeLengthRule) Check(item *AccrualEntry) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualEntryRequiredStoreIDRule struct {
	Message string
}

var _ AccrualEntryRule = (*AccrualEntryRequiredStoreIDRule)(nil)

func (a *AccrualEntryRequiredStoreIDRule) Check(item *AccrualEntry) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualEntryRequiredCurrencyRule struct {
	Message string
}

var _ AccrualEntryRule = (*AccrualEntryRequiredCurrencyRule)(nil)

func (a *AccrualEntryRequiredCurrencyRule) Check(item *AccrualEntry) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualEntryValidator runs every rule of a accrual entry.
type AccrualEntryValidator struct {
	Rules []AccrualEntryRule
}

func (a *AccrualEntryValidator) Validate(item *AccrualEntry) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (a *AccrualEntryValidator) RequireValid(item *AccrualEntry) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualEntryValidator) ValidateAll(items []*AccrualEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualEntryValidator() *AccrualEntryValidator {
	return &AccrualEntryValidator{
		Rules: []AccrualEntryRule{
			&AccrualEntryCodeLengthRule{MaxLength: 120},
			&AccrualEntryRequiredStoreIDRule{Message: "accrual entry needs an entry"},
			&AccrualEntryRequiredCurrencyRule{Message: "accrual entry needs a value"},
		},
	}
}

// AccrualEntryReport totals of accrual entries by name.
type AccrualEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualEntryReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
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

func BuildAccrualEntryReport(title string, items []*AccrualEntry, clockValue clock.Clock) *AccrualEntryReport {
	groups := collections.GroupBy(items, func(entry *AccrualEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualEntry) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AccrualEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAccrualEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
