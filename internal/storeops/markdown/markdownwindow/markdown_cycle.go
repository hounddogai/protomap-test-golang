package markdownwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownCycleStatus where a markdown cycle is in its life cycle.
type MarkdownCycleStatus string

const (
	MarkdownCycleStatusOpen     MarkdownCycleStatus = "open"
	MarkdownCycleStatusInReview MarkdownCycleStatus = "in_review"
	MarkdownCycleStatusResolved MarkdownCycleStatus = "resolved"
	MarkdownCycleStatusReopened MarkdownCycleStatus = "reopened"
	MarkdownCycleStatusArchived MarkdownCycleStatus = "archived"
)

// MarkdownCycle is a markdown cycle. Its code is unique within a tenant.
type MarkdownCycle struct {
	Code     string
	Title    string
	Retries  int
	Segment  string
	Aisle    string
	Approved bool
	Margin   float64
	Priority int
	Status   MarkdownCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownCycle) IsTerminal() bool {
	switch m.Status {
	case MarkdownCycleStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownCycle) CanMoveTo(next MarkdownCycleStatus) bool {
	switch m.Status {
	case MarkdownCycleStatusOpen:
		switch next {
		case MarkdownCycleStatusReopened:
			return true
		}
		return false
	case MarkdownCycleStatusInReview:
		switch next {
		case MarkdownCycleStatusResolved, MarkdownCycleStatusArchived:
			return true
		}
		return false
	case MarkdownCycleStatusResolved:
		return next == MarkdownCycleStatusArchived
	case MarkdownCycleStatusReopened:
		return next == MarkdownCycleStatusArchived
	}
	return false
}

func (m *MarkdownCycle) MoveTo(next MarkdownCycleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown cycle %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownCycle) Label() string {
	return fmt.Sprintf("%v %v", "markdown cycle", m.Code)
}

func (m *MarkdownCycle) NetValue() float64 {
	return math.Round((float64(m.Priority)+float64(m.Retries))*100) / 100
}

func (m *MarkdownCycle) Copy() *MarkdownCycle {
	return &MarkdownCycle{
		Code:     m.Code,
		Title:    m.Title,
		Retries:  m.Retries,
		Segment:  m.Segment,
		Aisle:    m.Aisle,
		Approved: m.Approved,
		Margin:   m.Margin,
		Priority: m.Priority,
		Status:   m.Status,
	}
}

func (m *MarkdownCycle) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewMarkdownCycle starts a markdown cycle in status open.
func NewMarkdownCycle(code string, title string) *MarkdownCycle {
	return &MarkdownCycle{
		Code:     code,
		Title:    title,
		Retries:  0,
		Segment:  "",
		Aisle:    "",
		Approved: false,
		Margin:   0.0,
		Priority: 0,
		Status:   MarkdownCycleStatusOpen,
	}
}

// MarkdownCycleRule is a rule a markdown cycle must pass. Check returns its problems, or none.
type MarkdownCycleRule interface {
	Check(item *MarkdownCycle) []string
}

type MarkdownCycleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownCycleRule = (*MarkdownCycleMarginRangeRule)(nil)

func (m *MarkdownCycleMarginRangeRule) Check(item *MarkdownCycle) []string {
	value := item.Margin
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownCyclePriorityRangeRule struct {
	Min int
	Max int
}

var _ MarkdownCycleRule = (*MarkdownCyclePriorityRangeRule)(nil)

func (m *MarkdownCyclePriorityRangeRule) Check(item *MarkdownCycle) []string {
	value := item.Priority
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownCycleCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownCycleRule = (*MarkdownCycleCodeLengthRule)(nil)

func (m *MarkdownCycleCodeLengthRule) Check(item *MarkdownCycle) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownCycleRetriesRangeRule struct {
	Min int
	Max int
}

var _ MarkdownCycleRule = (*MarkdownCycleRetriesRangeRule)(nil)

func (m *MarkdownCycleRetriesRangeRule) Check(item *MarkdownCycle) []string {
	value := item.Retries
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownCycleRequiredAisleRule struct {
	Message string
}

var _ MarkdownCycleRule = (*MarkdownCycleRequiredAisleRule)(nil)

func (m *MarkdownCycleRequiredAisleRule) Check(item *MarkdownCycle) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownCycleValidator runs every rule of a markdown cycle.
type MarkdownCycleValidator struct {
	Rules []MarkdownCycleRule
}

func (m *MarkdownCycleValidator) Validate(item *MarkdownCycle) []string {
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

func (m *MarkdownCycleValidator) RequireValid(item *MarkdownCycle) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownCycleValidator) ValidateAll(items []*MarkdownCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownCycleValidator() *MarkdownCycleValidator {
	return &MarkdownCycleValidator{
		Rules: []MarkdownCycleRule{
			&MarkdownCycleMarginRangeRule{Min: 3.6, Max: 1020.4},
			&MarkdownCyclePriorityRangeRule{Min: 16, Max: 255},
			&MarkdownCycleCodeLengthRule{MaxLength: 86400},
			&MarkdownCycleRetriesRangeRule{Min: 16, Max: 64},
			&MarkdownCycleRequiredAisleRule{Message: "markdown cycle needs a value"},
		},
	}
}

// MarkdownCycleFactor is one step of the markdown cycle calculation.
type MarkdownCycleFactor interface {
	Describe() string
	Adjust(item *MarkdownCycle, value float64) float64
}

type PercentMarkdownCycleAdjuster struct {
	Percent float64
}

var _ MarkdownCycleFactor = (*PercentMarkdownCycleAdjuster)(nil)

func (p *PercentMarkdownCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownCycleAdjuster) Adjust(item *MarkdownCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MarkdownCycleRetriesOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownCycleFactor = (*MarkdownCycleRetriesOffsetAdjuster)(nil)

func (m *MarkdownCycleRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", m.Weight)
}

func (m *MarkdownCycleRetriesOffsetAdjuster) Adjust(item *MarkdownCycle, value float64) float64 {
	return value + float64(item.Retries)*m.Weight
}

type SegmentMarkdownCycleAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownCycleFactor = (*SegmentMarkdownCycleAdjuster)(nil)

func (s *SegmentMarkdownCycleAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentMarkdownCycleAdjuster) Adjust(item *MarkdownCycle, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedMarkdownCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownCycleFactor = (*FlaggedMarkdownCycleAdjuster)(nil)

func (f *FlaggedMarkdownCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownCycleAdjuster) Adjust(item *MarkdownCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// MarkdownCycleEngine runs the markdown cycle steps in order and keeps a trace of each.
type MarkdownCycleEngine struct {
	Steps   []MarkdownCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownCycleEngine) Evaluate(item *MarkdownCycle) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownCycleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownCycleEngine) EvaluateAll(items []*MarkdownCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownCycleEngine(flagsValue *flags.Registry) *MarkdownCycleEngine {
	return &MarkdownCycleEngine{
		Steps: []MarkdownCycleFactor{
			&PercentMarkdownCycleAdjuster{Percent: 10.7},
			&MarkdownCycleRetriesOffsetAdjuster{Weight: 1.06},
			&SegmentMarkdownCycleAdjuster{Factors: map[string]float64{"online": 0.87, "south": 1.08}},
			&FlaggedMarkdownCycleAdjuster{Flags: flagsValue, Flag: "markdown-cycle-rolling", Percent: 0.8},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 71580.5,
	}
}

// MarkdownCycleView how screens and exports show a markdown cycle.
type MarkdownCycleView struct {
	Code         string
	TitleText    string
	Retries      string
	SegmentText  string
	Aisle        string
	ApprovedText string
	Margin       string
	PriorityText string
	StatusLabel  string
}

func ToMarkdownCycleView(item *MarkdownCycle) *MarkdownCycleView {
	return &MarkdownCycleView{
		Code:         item.Code,
		TitleText:    item.Title,
		Retries:      strconv.Itoa(item.Retries),
		SegmentText:  item.Segment,
		Aisle:        text.Truncate(item.Aisle, 120),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownCycleViews(items []*MarkdownCycle) []*MarkdownCycleView {
	views := []*MarkdownCycleView{}
	for _, item := range items {
		views = append(views, ToMarkdownCycleView(item))
	}
	return views
}

func SumMarkdownCycleView(view *MarkdownCycleView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedRetries) + parsedMargin + float64(parsedPriority), nil
}

// MarkdownCycleReport totals of markdown cycles by segment.
type MarkdownCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownCycleReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"segment", "count", "total", "share"})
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

func BuildMarkdownCycleReport(title string, items []*MarkdownCycle, clockValue clock.Clock) *MarkdownCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &MarkdownCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownCycleBudgetFit counts how many amounts fit in a budget of 93781.0, in order.
func MarkdownCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 93781.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeMarkdownCycleCode puts a markdown cycle code in its canonical MC- form.
func NormalizeMarkdownCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MC-") {
		return clean
	}
	return fmt.Sprintf("MC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyMarkdownCycle names the band a markdown cycle score falls in.
func ClassifyMarkdownCycle(score float64) string {
	if score < 34.6 {
		return "medium"
	}
	if score < 46.7 {
		return "critical"
	}
	if score < 98.5 {
		return "ok"
	}
	return "low"
}
