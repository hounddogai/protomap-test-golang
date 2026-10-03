// Package slot holds the fallback scorecard slot records of vendorhub's scorecard work, and the rules,
// stores, and calculations around them.
package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackScorecardSlotStatus where a fallback scorecard slot is in its life cycle.
type FallbackScorecardSlotStatus string

const (
	FallbackScorecardSlotStatusDraft     FallbackScorecardSlotStatus = "draft"
	FallbackScorecardSlotStatusPending   FallbackScorecardSlotStatus = "pending"
	FallbackScorecardSlotStatusActive    FallbackScorecardSlotStatus = "active"
	FallbackScorecardSlotStatusSuspended FallbackScorecardSlotStatus = "suspended"
	FallbackScorecardSlotStatusClosed    FallbackScorecardSlotStatus = "closed"
)

// FallbackScorecardSlot is a fallback scorecard slot as the scorecard team keeps it.
type FallbackScorecardSlot struct {
	Code         string
	Label        string
	FloorValue   float64
	LeadTimeDays int
	Phone        string
	StoreID      string
	Ceiling      float64
	Status       FallbackScorecardSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackScorecardSlot) IsTerminal() bool {
	switch f.Status {
	case FallbackScorecardSlotStatusClosed:
		return true
	}
	return false
}

func (f *FallbackScorecardSlot) CanMoveTo(next FallbackScorecardSlotStatus) bool {
	switch f.Status {
	case FallbackScorecardSlotStatusDraft:
		return next == FallbackScorecardSlotStatusSuspended
	case FallbackScorecardSlotStatusPending:
		switch next {
		case FallbackScorecardSlotStatusSuspended, FallbackScorecardSlotStatusClosed:
			return true
		}
		return false
	case FallbackScorecardSlotStatusActive:
		switch next {
		case FallbackScorecardSlotStatusClosed:
			return true
		}
		return false
	case FallbackScorecardSlotStatusSuspended:
		switch next {
		case FallbackScorecardSlotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackScorecardSlot) MoveTo(next FallbackScorecardSlotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback scorecard slot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackScorecardSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback scorecard slot", f.Code)
}

func (f *FallbackScorecardSlot) AdjustedTotal() float64 {
	return math.Round(f.Ceiling*f.FloorValue*100) / 100
}

func (f *FallbackScorecardSlot) Copy() *FallbackScorecardSlot {
	return &FallbackScorecardSlot{
		Code:         f.Code,
		Label:        f.Label,
		FloorValue:   f.FloorValue,
		LeadTimeDays: f.LeadTimeDays,
		Phone:        f.Phone,
		StoreID:      f.StoreID,
		Ceiling:      f.Ceiling,
		Status:       f.Status,
	}
}

func (f *FallbackScorecardSlot) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackScorecardSlot starts a fallback scorecard slot in status draft.
func NewFallbackScorecardSlot(code string, label string) *FallbackScorecardSlot {
	return &FallbackScorecardSlot{
		Code:         code,
		Label:        label,
		FloorValue:   0.0,
		LeadTimeDays: 0,
		Phone:        "",
		StoreID:      "",
		Ceiling:      0.0,
		Status:       FallbackScorecardSlotStatusDraft,
	}
}

// FallbackScorecardSlotRule is a rule a fallback scorecard slot must pass. Check returns its problems, or
// none.
type FallbackScorecardSlotRule interface {
	Check(item *FallbackScorecardSlot) []string
}

type FallbackScorecardSlotFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackScorecardSlotRule = (*FallbackScorecardSlotFloorValueRangeRule)(nil)

func (f *FallbackScorecardSlotFloorValueRangeRule) Check(item *FallbackScorecardSlot) []string {
	value := item.FloorValue
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackScorecardSlotLabelLengthRule struct {
	MaxLength int
}

var _ FallbackScorecardSlotRule = (*FallbackScorecardSlotLabelLengthRule)(nil)

func (f *FallbackScorecardSlotLabelLengthRule) Check(item *FallbackScorecardSlot) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackScorecardSlotPhoneLengthRule struct {
	MaxLength int
}

var _ FallbackScorecardSlotRule = (*FallbackScorecardSlotPhoneLengthRule)(nil)

func (f *FallbackScorecardSlotPhoneLengthRule) Check(item *FallbackScorecardSlot) []string {
	size := len(item.Phone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackScorecardSlotValidator runs every rule of a fallback scorecard slot.
type FallbackScorecardSlotValidator struct {
	Rules []FallbackScorecardSlotRule
}

func (f *FallbackScorecardSlotValidator) Validate(item *FallbackScorecardSlot) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackScorecardSlotValidator) RequireValid(item *FallbackScorecardSlot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackScorecardSlotValidator) ValidateAll(items []*FallbackScorecardSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackScorecardSlotValidator() *FallbackScorecardSlotValidator {
	return &FallbackScorecardSlotValidator{
		Rules: []FallbackScorecardSlotRule{
			&FallbackScorecardSlotFloorValueRangeRule{Min: 4.7, Max: 4906.4},
			&FallbackScorecardSlotLabelLengthRule{MaxLength: 32},
			&FallbackScorecardSlotPhoneLengthRule{MaxLength: 16},
		},
	}
}

// FallbackScorecardSlotView how screens and exports show a fallback scorecard slot.
type FallbackScorecardSlotView struct {
	Code             string
	Label            string
	FloorValue       string
	LeadTimeDaysText string
	PhoneText        string
	StoreIDText      string
	Ceiling          string
	StatusLabel      string
}

func ToFallbackScorecardSlotView(item *FallbackScorecardSlot) *FallbackScorecardSlotView {
	return &FallbackScorecardSlotView{
		Code:             item.Code,
		Label:            text.Truncate(item.Label, 40),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		PhoneText:        item.Phone,
		StoreIDText:      text.Truncate(item.StoreID, 64),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackScorecardSlotViews(items []*FallbackScorecardSlot) []*FallbackScorecardSlotView {
	views := []*FallbackScorecardSlotView{}
	for _, item := range items {
		views = append(views, ToFallbackScorecardSlotView(item))
	}
	return views
}

func SumFallbackScorecardSlotView(view *FallbackScorecardSlotView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedFloorValue + float64(parsedLeadTimeDays) + parsedCeiling, nil
}

// FallbackScorecardSlotReport totals of fallback scorecard slots by label.
type FallbackScorecardSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackScorecardSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackScorecardSlotReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackScorecardSlotReport(title string, items []*FallbackScorecardSlot, clockValue clock.Clock) *FallbackScorecardSlotReport {
	groups := collections.GroupBy(items, func(entry *FallbackScorecardSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackScorecardSlot) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackScorecardSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeFallbackScorecardSlotCode puts a fallback scorecard slot code in its canonical FSS- form.
func NormalizeFallbackScorecardSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FSS-") {
		return clean
	}
	return fmt.Sprintf("FSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFallbackScorecardSlot runs the default retry policy against a probe that succeeds late.
func ProbeFallbackScorecardSlot() int {
	policy := retry.DefaultPolicy("fallback-scorecard-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
