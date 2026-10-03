package window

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

// MarkdownGroupStatus where a markdown group is in its life cycle.
type MarkdownGroupStatus string

const (
	MarkdownGroupStatusOpen     MarkdownGroupStatus = "open"
	MarkdownGroupStatusInReview MarkdownGroupStatus = "in_review"
	MarkdownGroupStatusResolved MarkdownGroupStatus = "resolved"
	MarkdownGroupStatusReopened MarkdownGroupStatus = "reopened"
	MarkdownGroupStatusArchived MarkdownGroupStatus = "archived"
)

// MarkdownGroup is a markdown group. Its code is unique within a tenant.
type MarkdownGroup struct {
	Code         string
	Title        string
	Retries      int
	SKU          string
	Rate         float64
	Unit         string
	Version      int
	LeadTimeDays int
	Minimum      float64
	Limit        int
	VendorID     string
	Status       MarkdownGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownGroup) IsTerminal() bool {
	switch m.Status {
	case MarkdownGroupStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownGroup) CanMoveTo(next MarkdownGroupStatus) bool {
	switch m.Status {
	case MarkdownGroupStatusOpen:
		return next == MarkdownGroupStatusReopened || next == MarkdownGroupStatusArchived
	case MarkdownGroupStatusInReview:
		return next == MarkdownGroupStatusReopened || next == MarkdownGroupStatusArchived
	case MarkdownGroupStatusResolved:
		switch next {
		case MarkdownGroupStatusReopened:
			return true
		}
		return false
	case MarkdownGroupStatusReopened:
		switch next {
		case MarkdownGroupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownGroup) MoveTo(next MarkdownGroupStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown group %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Version += 1
	return nil
}

func (m *MarkdownGroup) Label() string {
	return fmt.Sprintf("%v %v", "markdown group", m.Code)
}

func (m *MarkdownGroup) NetExposure() float64 {
	return math.Round((float64(m.LeadTimeDays)+float64(m.Version))*100) / 100
}

func (m *MarkdownGroup) Copy() *MarkdownGroup {
	return &MarkdownGroup{
		Code:         m.Code,
		Title:        m.Title,
		Retries:      m.Retries,
		SKU:          m.SKU,
		Rate:         m.Rate,
		Unit:         m.Unit,
		Version:      m.Version,
		LeadTimeDays: m.LeadTimeDays,
		Minimum:      m.Minimum,
		Limit:        m.Limit,
		VendorID:     m.VendorID,
		Status:       m.Status,
	}
}

func (m *MarkdownGroup) GroupKey() string {
	return text.Normalize(m.Unit)
}

// NewMarkdownGroup starts a markdown group in status open.
func NewMarkdownGroup(code string, title string) *MarkdownGroup {
	return &MarkdownGroup{
		Code:         code,
		Title:        title,
		Retries:      0,
		SKU:          "",
		Rate:         0.0,
		Unit:         "",
		Version:      0,
		LeadTimeDays: 0,
		Minimum:      0.0,
		Limit:        0,
		VendorID:     "",
		Status:       MarkdownGroupStatusOpen,
	}
}

// MarkdownGroupRule is a rule a markdown group must pass. Check returns its problems, or none.
type MarkdownGroupRule interface {
	Check(item *MarkdownGroup) []string
}

type MarkdownGroupRequiredSKURule struct {
	Message string
}

var _ MarkdownGroupRule = (*MarkdownGroupRequiredSKURule)(nil)

func (m *MarkdownGroupRequiredSKURule) Check(item *MarkdownGroup) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownGroupVersionRangeRule struct {
	Min int
	Max int
}

var _ MarkdownGroupRule = (*MarkdownGroupVersionRangeRule)(nil)

func (m *MarkdownGroupVersionRangeRule) Check(item *MarkdownGroup) []string {
	value := item.Version
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownGroupCodePrefixRule struct {
	Prefix string
}

var _ MarkdownGroupRule = (*MarkdownGroupCodePrefixRule)(nil)

func (m *MarkdownGroupCodePrefixRule) Check(item *MarkdownGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownGroupRequiredUnitRule struct {
	Message string
}

var _ MarkdownGroupRule = (*MarkdownGroupRequiredUnitRule)(nil)

func (m *MarkdownGroupRequiredUnitRule) Check(item *MarkdownGroup) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownGroupValidator runs every rule of a markdown group.
type MarkdownGroupValidator struct {
	Rules []MarkdownGroupRule
}

func (m *MarkdownGroupValidator) Validate(item *MarkdownGroup) []string {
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

func (m *MarkdownGroupValidator) RequireValid(item *MarkdownGroup) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownGroupValidator) ValidateAll(items []*MarkdownGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownGroupValidator() *MarkdownGroupValidator {
	return &MarkdownGroupValidator{
		Rules: []MarkdownGroupRule{
			&MarkdownGroupRequiredSKURule{Message: "markdown group needs a value"},
			&MarkdownGroupVersionRangeRule{Min: 32, Max: 1000},
			&MarkdownGroupCodePrefixRule{Prefix: "ACM"},
			&MarkdownGroupRequiredUnitRule{Message: "markdown group needs a value"},
		},
	}
}

// MarkdownGroupAdjuster is one step of the markdown group calculation.
type MarkdownGroupAdjuster interface {
	Describe() string
	Adjust(item *MarkdownGroup, value float64) float64
}

type MinimumMarkdownGroupAdjuster struct {
	Minimum float64
}

var _ MarkdownGroupAdjuster = (*MinimumMarkdownGroupAdjuster)(nil)

func (m *MinimumMarkdownGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownGroupAdjuster) Adjust(item *MarkdownGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitMarkdownGroupAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownGroupAdjuster = (*UnitMarkdownGroupAdjuster)(nil)

func (u *UnitMarkdownGroupAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitMarkdownGroupAdjuster) Adjust(item *MarkdownGroup, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedMarkdownGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownGroupAdjuster = (*FlaggedMarkdownGroupAdjuster)(nil)

func (f *FlaggedMarkdownGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownGroupAdjuster) Adjust(item *MarkdownGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingMarkdownGroupAdjuster struct {
	Step float64
}

var _ MarkdownGroupAdjuster = (*RoundingMarkdownGroupAdjuster)(nil)

func (r *RoundingMarkdownGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownGroupAdjuster) Adjust(item *MarkdownGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapMarkdownGroupAdjuster struct {
	Cap float64
}

var _ MarkdownGroupAdjuster = (*CapMarkdownGroupAdjuster)(nil)

func (c *CapMarkdownGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownGroupAdjuster) Adjust(item *MarkdownGroup, value float64) float64 {
	return min(value, c.Cap)
}

// MarkdownGroupEngine runs the markdown group steps in order and keeps a trace of each.
type MarkdownGroupEngine struct {
	Steps   []MarkdownGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownGroupEngine) Price(item *MarkdownGroup) float64 {
	current := item.NetExposure()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownGroupEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownGroupEngine) EvaluateAll(items []*MarkdownGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultMarkdownGroupEngine(flagsValue *flags.Registry) *MarkdownGroupEngine {
	return &MarkdownGroupEngine{
		Steps: []MarkdownGroupAdjuster{
			&MinimumMarkdownGroupAdjuster{Minimum: 22.4},
			&UnitMarkdownGroupAdjuster{Factors: map[string]float64{"online": 0.77}},
			&FlaggedMarkdownGroupAdjuster{Flags: flagsValue, Flag: "markdown-group-global", Percent: -4.9},
			&RoundingMarkdownGroupAdjuster{Step: 1.0},
			&CapMarkdownGroupAdjuster{Cap: 35148.0},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 1326.7,
	}
}

// MarkdownGroupView how screens and exports show a markdown group.
type MarkdownGroupView struct {
	CodeText     string
	TitleText    string
	Retries      string
	SKU          string
	RateText     string
	Unit         string
	Version      string
	LeadTimeDays string
	Minimum      string
	Limit        string
	VendorIDText string
	StatusLabel  string
}

func ToMarkdownGroupView(item *MarkdownGroup) *MarkdownGroupView {
	return &MarkdownGroupView{
		CodeText:     text.Truncate(item.Code, 64),
		TitleText:    item.Title,
		Retries:      strconv.Itoa(item.Retries),
		SKU:          item.SKU,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Unit:         item.Unit,
		Version:      strconv.Itoa(item.Version),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		VendorIDText: item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownGroupViews(items []*MarkdownGroup) []*MarkdownGroupView {
	views := []*MarkdownGroupView{}
	for _, item := range items {
		views = append(views, ToMarkdownGroupView(item))
	}
	return views
}

func SumMarkdownGroupView(view *MarkdownGroupView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedRetries) + parsedRate + float64(parsedVersion), nil
}

// MarkdownGroupReport totals of markdown groups by unit.
type MarkdownGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownGroupReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"unit", "count", "total", "share"})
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

func BuildMarkdownGroupReport(title string, items []*MarkdownGroup, clockValue clock.Clock) *MarkdownGroupReport {
	groups := collections.GroupBy(items, func(entry *MarkdownGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *MarkdownGroup) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &MarkdownGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyMarkdownGroup names the band a markdown group score falls in.
func ClassifyMarkdownGroup(score float64) string {
	if score < 28.1 {
		return "ok"
	}
	if score < 76.1 {
		return "minimal"
	}
	return "watch"
}

// MarkdownGroupBudgetFit counts how many amounts fit in a budget of 55340.0, in order.
func MarkdownGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55340.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MarkdownGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
