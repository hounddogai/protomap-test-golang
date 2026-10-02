// Package mapping holds the appointment mapping records of clienteling's appointment work, and the rules,
// stores, and calculations around them.
package mapping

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

// AppointmentMappingStatus where a appointment mapping is in its life cycle.
type AppointmentMappingStatus string

const (
	AppointmentMappingStatusDraft     AppointmentMappingStatus = "draft"
	AppointmentMappingStatusPending   AppointmentMappingStatus = "pending"
	AppointmentMappingStatusActive    AppointmentMappingStatus = "active"
	AppointmentMappingStatusSuspended AppointmentMappingStatus = "suspended"
	AppointmentMappingStatusClosed    AppointmentMappingStatus = "closed"
)

// AppointmentMapping is a appointment mapping. Its code is unique within a tenant.
type AppointmentMapping struct {
	Code     string
	Title    string
	Aisle    string
	Score    float64
	Revision int
	Status   AppointmentMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentMapping) IsTerminal() bool {
	switch a.Status {
	case AppointmentMappingStatusClosed:
		return true
	}
	return false
}

func (a *AppointmentMapping) CanMoveTo(next AppointmentMappingStatus) bool {
	switch a.Status {
	case AppointmentMappingStatusDraft:
		switch next {
		case AppointmentMappingStatusPending, AppointmentMappingStatusSuspended:
			return true
		}
		return false
	case AppointmentMappingStatusPending:
		switch next {
		case AppointmentMappingStatusActive, AppointmentMappingStatusSuspended:
			return true
		}
		return false
	case AppointmentMappingStatusActive:
		return next == AppointmentMappingStatusSuspended
	case AppointmentMappingStatusSuspended:
		switch next {
		case AppointmentMappingStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentMapping) MoveTo(next AppointmentMappingStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment mapping %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Revision += 1
	return nil
}

func (a *AppointmentMapping) Label() string {
	return fmt.Sprintf("%v %v", "appointment mapping", a.Code)
}

func (a *AppointmentMapping) NetTotal() float64 {
	return math.Round((a.Score-float64(a.Revision))*100) / 100
}

func (a *AppointmentMapping) Copy() *AppointmentMapping {
	return &AppointmentMapping{
		Code:     a.Code,
		Title:    a.Title,
		Aisle:    a.Aisle,
		Score:    a.Score,
		Revision: a.Revision,
		Status:   a.Status,
	}
}

func (a *AppointmentMapping) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAppointmentMapping starts a appointment mapping in status draft.
func NewAppointmentMapping(code string, title string) *AppointmentMapping {
	return &AppointmentMapping{
		Code:     code,
		Title:    title,
		Aisle:    "",
		Score:    0.0,
		Revision: 0,
		Status:   AppointmentMappingStatusDraft,
	}
}

// AppointmentMappingRule is a rule a appointment mapping must pass. Check returns its problems, or none.
type AppointmentMappingRule interface {
	Check(item *AppointmentMapping) []string
}

type AppointmentMappingAllowedCodeRule struct {
	Allowed []string
}

var _ AppointmentMappingRule = (*AppointmentMappingAllowedCodeRule)(nil)

func (a *AppointmentMappingAllowedCodeRule) Check(item *AppointmentMapping) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type AppointmentMappingAisleLengthRule struct {
	MaxLength int
}

var _ AppointmentMappingRule = (*AppointmentMappingAisleLengthRule)(nil)

func (a *AppointmentMappingAisleLengthRule) Check(item *AppointmentMapping) []string {
	size := len(item.Aisle)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentMappingRevisionRangeRule struct {
	Min int
	Max int
}

var _ AppointmentMappingRule = (*AppointmentMappingRevisionRangeRule)(nil)

func (a *AppointmentMappingRevisionRangeRule) Check(item *AppointmentMapping) []string {
	value := item.Revision
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentMappingCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentMappingRule = (*AppointmentMappingCodeLengthRule)(nil)

func (a *AppointmentMappingCodeLengthRule) Check(item *AppointmentMapping) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentMappingCodePrefixRule struct {
	Prefix string
}

var _ AppointmentMappingRule = (*AppointmentMappingCodePrefixRule)(nil)

func (a *AppointmentMappingCodePrefixRule) Check(item *AppointmentMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentMappingRequiredTitleRule struct {
	Message string
}

var _ AppointmentMappingRule = (*AppointmentMappingRequiredTitleRule)(nil)

func (a *AppointmentMappingRequiredTitleRule) Check(item *AppointmentMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AppointmentMappingValidator runs every rule of a appointment mapping.
type AppointmentMappingValidator struct {
	Rules []AppointmentMappingRule
}

func (a *AppointmentMappingValidator) Validate(item *AppointmentMapping) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentMappingValidator) RequireValid(item *AppointmentMapping) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentMappingValidator) ValidateAll(items []*AppointmentMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentMappingValidator() *AppointmentMappingValidator {
	return &AppointmentMappingValidator{
		Rules: []AppointmentMappingRule{
			&AppointmentMappingAllowedCodeRule{Allowed: []string{"batched"}},
			&AppointmentMappingAisleLengthRule{MaxLength: 1000},
			&AppointmentMappingRevisionRangeRule{Min: 255, Max: 3600},
			&AppointmentMappingCodeLengthRule{MaxLength: 1000},
			&AppointmentMappingCodePrefixRule{Prefix: "OPS"},
			&AppointmentMappingRequiredTitleRule{Message: "appointment mapping needs a value"},
		},
	}
}

// AppointmentMappingReport totals of appointment mappings by title.
type AppointmentMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentMappingReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAppointmentMappingReport(title string, items []*AppointmentMapping, clockValue clock.Clock) *AppointmentMappingReport {
	groups := collections.GroupBy(items, func(entry *AppointmentMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentMapping) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AppointmentMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeAppointmentMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
