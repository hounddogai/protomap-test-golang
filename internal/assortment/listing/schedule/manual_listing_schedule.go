// Package schedule holds the manual listing schedule records of assortment's listing work, and the rules,
// stores, and calculations around them.
package schedule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualListingScheduleStatus where a manual listing schedule is in its life cycle.
type ManualListingScheduleStatus string

const (
	ManualListingScheduleStatusOpen     ManualListingScheduleStatus = "open"
	ManualListingScheduleStatusInReview ManualListingScheduleStatus = "in_review"
	ManualListingScheduleStatusResolved ManualListingScheduleStatus = "resolved"
	ManualListingScheduleStatusReopened ManualListingScheduleStatus = "reopened"
	ManualListingScheduleStatusArchived ManualListingScheduleStatus = "archived"
)

// ManualListingSchedule is one manual listing schedule, with what the planners need to act on it.
type ManualListingSchedule struct {
	Code        string
	Title       string
	Description string
	PackSize    int
	FloorValue  float64
	Aisle       string
	Margin      float64
	WindowDays  int
	Reviewer    string
	Status      ManualListingScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualListingSchedule) IsTerminal() bool {
	switch m.Status {
	case ManualListingScheduleStatusArchived:
		return true
	}
	return false
}

func (m *ManualListingSchedule) CanMoveTo(next ManualListingScheduleStatus) bool {
	switch m.Status {
	case ManualListingScheduleStatusOpen:
		switch next {
		case ManualListingScheduleStatusInReview:
			return true
		}
		return false
	case ManualListingScheduleStatusInReview:
		return next == ManualListingScheduleStatusResolved || next == ManualListingScheduleStatusReopened
	case ManualListingScheduleStatusResolved:
		switch next {
		case ManualListingScheduleStatusReopened, ManualListingScheduleStatusArchived:
			return true
		}
		return false
	case ManualListingScheduleStatusReopened:
		return next == ManualListingScheduleStatusArchived
	}
	return false
}

func (m *ManualListingSchedule) MoveTo(next ManualListingScheduleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual listing schedule %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualListingSchedule) Label() string {
	return fmt.Sprintf("%v %v", "manual listing schedule", m.Code)
}

func (m *ManualListingSchedule) NetExposure() float64 {
	return math.Round((float64(m.PackSize)-float64(m.WindowDays))*100) / 100
}

func (m *ManualListingSchedule) Copy() *ManualListingSchedule {
	return &ManualListingSchedule{
		Code:        m.Code,
		Title:       m.Title,
		Description: m.Description,
		PackSize:    m.PackSize,
		FloorValue:  m.FloorValue,
		Aisle:       m.Aisle,
		Margin:      m.Margin,
		WindowDays:  m.WindowDays,
		Reviewer:    m.Reviewer,
		Status:      m.Status,
	}
}

func (m *ManualListingSchedule) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewManualListingSchedule starts a manual listing schedule in status open.
func NewManualListingSchedule(code string, title string) *ManualListingSchedule {
	return &ManualListingSchedule{
		Code:        code,
		Title:       title,
		Description: "",
		PackSize:    0,
		FloorValue:  0.0,
		Aisle:       "",
		Margin:      0.0,
		WindowDays:  0,
		Reviewer:    "",
		Status:      ManualListingScheduleStatusOpen,
	}
}

// ManualListingScheduleRule is a rule a manual listing schedule must pass. Check returns its problems, or
// none.
type ManualListingScheduleRule interface {
	Check(item *ManualListingSchedule) []string
}

type ManualListingScheduleAllowedDescriptionRule struct {
	Allowed []string
}

var _ ManualListingScheduleRule = (*ManualListingScheduleAllowedDescriptionRule)(nil)

func (m *ManualListingScheduleAllowedDescriptionRule) Check(item *ManualListingSchedule) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is above maximum", item.Description)}
	}
	return []string{}
}

type ManualListingScheduleAisleLengthRule struct {
	MaxLength int
}

var _ ManualListingScheduleRule = (*ManualListingScheduleAisleLengthRule)(nil)

func (m *ManualListingScheduleAisleLengthRule) Check(item *ManualListingSchedule) []string {
	size := len(item.Aisle)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualListingScheduleRequiredDescriptionRule struct {
	Message string
}

var _ ManualListingScheduleRule = (*ManualListingScheduleRequiredDescriptionRule)(nil)

func (m *ManualListingScheduleRequiredDescriptionRule) Check(item *ManualListingSchedule) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualListingScheduleRequiredCodeRule struct {
	Message string
}

var _ ManualListingScheduleRule = (*ManualListingScheduleRequiredCodeRule)(nil)

func (m *ManualListingScheduleRequiredCodeRule) Check(item *ManualListingSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualListingScheduleCodeLengthRule struct {
	MaxLength int
}

var _ ManualListingScheduleRule = (*ManualListingScheduleCodeLengthRule)(nil)

func (m *ManualListingScheduleCodeLengthRule) Check(item *ManualListingSchedule) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualListingScheduleValidator runs every rule of a manual listing schedule.
type ManualListingScheduleValidator struct {
	Rules []ManualListingScheduleRule
}

func (m *ManualListingScheduleValidator) Validate(item *ManualListingSchedule) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualListingScheduleValidator) RequireValid(item *ManualListingSchedule) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualListingScheduleValidator) ValidateAll(items []*ManualListingSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualListingScheduleValidator() *ManualListingScheduleValidator {
	return &ManualListingScheduleValidator{
		Rules: []ManualListingScheduleRule{
			&ManualListingScheduleAllowedDescriptionRule{Allowed: []string{"adaptive"}},
			&ManualListingScheduleAisleLengthRule{MaxLength: 80},
			&ManualListingScheduleRequiredDescriptionRule{Message: "manual listing schedule needs this field"},
			&ManualListingScheduleRequiredCodeRule{Message: "manual listing schedule needs a value"},
			&ManualListingScheduleCodeLengthRule{MaxLength: 16},
		},
	}
}

// ManualListingScheduleAdjuster is one step of the manual listing schedule calculation.
type ManualListingScheduleAdjuster interface {
	Describe() string
	Adjust(item *ManualListingSchedule, value float64) float64
}

type ManualListingScheduleMarginOffsetAdjuster struct {
	Weight float64
}

var _ ManualListingScheduleAdjuster = (*ManualListingScheduleMarginOffsetAdjuster)(nil)

func (m *ManualListingScheduleMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", m.Weight)
}

func (m *ManualListingScheduleMarginOffsetAdjuster) Adjust(item *ManualListingSchedule, value float64) float64 {
	return value + item.Margin*m.Weight
}

type TieredManualListingScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualListingScheduleAdjuster = (*TieredManualListingScheduleAdjuster)(nil)

func (tmlsa *TieredManualListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmlsa.Bounds))
}

func (tmlsa *TieredManualListingScheduleAdjuster) Adjust(item *ManualListingSchedule, value float64) float64 {
	for index := range len(tmlsa.Bounds) {
		if value <= tmlsa.Bounds[index] && index < len(tmlsa.Rates) {
			return value * tmlsa.Rates[index]
		}
	}
	return value
}

type FlaggedManualListingScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualListingScheduleAdjuster = (*FlaggedManualListingScheduleAdjuster)(nil)

func (f *FlaggedManualListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualListingScheduleAdjuster) Adjust(item *ManualListingSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapManualListingScheduleAdjuster struct {
	Cap float64
}

var _ ManualListingScheduleAdjuster = (*CapManualListingScheduleAdjuster)(nil)

func (c *CapManualListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualListingScheduleAdjuster) Adjust(item *ManualListingSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TitleManualListingScheduleAdjuster struct {
	Factors map[string]float64
}

var _ ManualListingScheduleAdjuster = (*TitleManualListingScheduleAdjuster)(nil)

func (tmlsa *TitleManualListingScheduleAdjuster) Describe() string {
	return "by title"
}

func (tmlsa *TitleManualListingScheduleAdjuster) Adjust(item *ManualListingSchedule, value float64) float64 {
	factor, ok := tmlsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ManualListingScheduleEngine runs the manual listing schedule steps in order and keeps a trace of each.
type ManualListingScheduleEngine struct {
	Steps   []ManualListingScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualListingScheduleEngine) Price(item *ManualListingSchedule) float64 {
	current := item.NetExposure()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualListingScheduleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualListingScheduleEngine) EvaluateAll(items []*ManualListingSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultManualListingScheduleEngine(flagsValue *flags.Registry) *ManualListingScheduleEngine {
	return &ManualListingScheduleEngine{
		Steps: []ManualListingScheduleAdjuster{
			&ManualListingScheduleMarginOffsetAdjuster{Weight: 1.59},
			&TieredManualListingScheduleAdjuster{
				Bounds: []float64{5072.0, 5701.0, 8017.0},
				Rates:  []float64{0.96, 1.16, 0.87},
			},
			&FlaggedManualListingScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-listing-schedule-scheduled",
				Percent: 4.9,
			},
			&CapManualListingScheduleAdjuster{Cap: 7693.0},
			&TitleManualListingScheduleAdjuster{Factors: map[string]float64{"south": 1.29, "online": 1.32}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 8792.9,
	}
}

// ManualListingScheduleReport totals of manual listing schedules by title.
type ManualListingScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualListingScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualListingScheduleReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualListingScheduleReport(title string, items []*ManualListingSchedule, clockValue clock.Clock) *ManualListingScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &ManualListingScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeManualListingSchedule runs the default retry policy against a probe that succeeds late.
func ProbeManualListingSchedule() int {
	policy := retry.DefaultPolicy("manual-listing-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualListingScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func MergeManualListingScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ManualListingScheduleBudgetFit counts how many amounts fit in a budget of 50039.0, in order.
func ManualListingScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50039.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
