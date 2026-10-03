package variance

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

// AppointmentGroupStatus where a appointment group is in its life cycle.
type AppointmentGroupStatus string

const (
	AppointmentGroupStatusOpen     AppointmentGroupStatus = "open"
	AppointmentGroupStatusInReview AppointmentGroupStatus = "in_review"
	AppointmentGroupStatusResolved AppointmentGroupStatus = "resolved"
	AppointmentGroupStatusReopened AppointmentGroupStatus = "reopened"
	AppointmentGroupStatusArchived AppointmentGroupStatus = "archived"
)

// AppointmentGroup is the record of a appointment group and its current status.
type AppointmentGroup struct {
	Code         string
	Label        string
	ContactEmail string
	Timezone     string
	VendorID     string
	Revision     int
	Locale       string
	Archived     bool
	Status       AppointmentGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentGroup) IsTerminal() bool {
	switch a.Status {
	case AppointmentGroupStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentGroup) CanMoveTo(next AppointmentGroupStatus) bool {
	switch a.Status {
	case AppointmentGroupStatusOpen:
		return next == AppointmentGroupStatusReopened
	case AppointmentGroupStatusInReview:
		switch next {
		case AppointmentGroupStatusResolved, AppointmentGroupStatusArchived:
			return true
		}
		return false
	case AppointmentGroupStatusResolved:
		switch next {
		case AppointmentGroupStatusArchived:
			return true
		}
		return false
	case AppointmentGroupStatusReopened:
		switch next {
		case AppointmentGroupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentGroup) MoveTo(next AppointmentGroupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment group %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Revision += 1
	return nil
}

func (a *AppointmentGroup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Label)
}

func (a *AppointmentGroup) MeasuredValue() float64 {
	return float64(a.Revision)
}

func (a *AppointmentGroup) Copy() *AppointmentGroup {
	return &AppointmentGroup{
		Code:         a.Code,
		Label:        a.Label,
		ContactEmail: a.ContactEmail,
		Timezone:     a.Timezone,
		VendorID:     a.VendorID,
		Revision:     a.Revision,
		Locale:       a.Locale,
		Archived:     a.Archived,
		Status:       a.Status,
	}
}

func (a *AppointmentGroup) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAppointmentGroup starts a appointment group in status open.
func NewAppointmentGroup(code string, label string) *AppointmentGroup {
	return &AppointmentGroup{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Timezone:     "",
		VendorID:     "",
		Revision:     0,
		Locale:       "",
		Archived:     false,
		Status:       AppointmentGroupStatusOpen,
	}
}

// AppointmentGroupRule is a rule a appointment group must pass. Check returns its problems, or none.
type AppointmentGroupRule interface {
	Check(item *AppointmentGroup) []string
}

type AppointmentGroupRequiredLabelRule struct {
	Message string
}

var _ AppointmentGroupRule = (*AppointmentGroupRequiredLabelRule)(nil)

func (a *AppointmentGroupRequiredLabelRule) Check(item *AppointmentGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentGroupContactEmailLengthRule struct {
	MaxLength int
}

var _ AppointmentGroupRule = (*AppointmentGroupContactEmailLengthRule)(nil)

func (a *AppointmentGroupContactEmailLengthRule) Check(item *AppointmentGroup) []string {
	size := len(item.ContactEmail)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentGroupLabelLengthRule struct {
	MaxLength int
}

var _ AppointmentGroupRule = (*AppointmentGroupLabelLengthRule)(nil)

func (a *AppointmentGroupLabelLengthRule) Check(item *AppointmentGroup) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentGroupValidator runs every rule of a appointment group.
type AppointmentGroupValidator struct {
	Rules []AppointmentGroupRule
}

func (a *AppointmentGroupValidator) Validate(item *AppointmentGroup) []string {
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

func (a *AppointmentGroupValidator) RequireValid(item *AppointmentGroup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentGroupValidator) ValidateAll(items []*AppointmentGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentGroupValidator() *AppointmentGroupValidator {
	return &AppointmentGroupValidator{
		Rules: []AppointmentGroupRule{
			&AppointmentGroupRequiredLabelRule{Message: "appointment group needs an entry"},
			&AppointmentGroupContactEmailLengthRule{MaxLength: 80},
			&AppointmentGroupLabelLengthRule{MaxLength: 16},
		},
	}
}

// AppointmentGroupReport totals of appointment groups by locale.
type AppointmentGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentGroupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"locale", "count", "total", "share"})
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

func BuildAppointmentGroupReport(title string, items []*AppointmentGroup, clockValue clock.Clock) *AppointmentGroupReport {
	groups := collections.GroupBy(items, func(entry *AppointmentGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentGroup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyAppointmentGroup names the band a appointment group score falls in.
func ClassifyAppointmentGroup(score float64) string {
	if score < 11.9 {
		return "low"
	}
	if score < 43.2 {
		return "watch"
	}
	if score < 68.0 {
		return "medium"
	}
	if score < 99.4 {
		return "minimal"
	}
	return "elevated"
}

func AppointmentGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
