package policy

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownMappingStatus where a markdown mapping is in its life cycle.
type MarkdownMappingStatus string

const (
	MarkdownMappingStatusOpen     MarkdownMappingStatus = "open"
	MarkdownMappingStatusInReview MarkdownMappingStatus = "in_review"
	MarkdownMappingStatusResolved MarkdownMappingStatus = "resolved"
	MarkdownMappingStatusReopened MarkdownMappingStatus = "reopened"
	MarkdownMappingStatusArchived MarkdownMappingStatus = "archived"
)

// MarkdownMapping is one markdown mapping, with what the planners need to act on it.
type MarkdownMapping struct {
	Code       string
	Title      string
	BasketSize int
	EndsAt     int
	Cost       float64
	Summary    string
	Amount     float64
	Status     MarkdownMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownMapping) IsTerminal() bool {
	switch m.Status {
	case MarkdownMappingStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownMapping) CanMoveTo(next MarkdownMappingStatus) bool {
	switch m.Status {
	case MarkdownMappingStatusOpen:
		switch next {
		case MarkdownMappingStatusResolved, MarkdownMappingStatusReopened:
			return true
		}
		return false
	case MarkdownMappingStatusInReview:
		switch next {
		case MarkdownMappingStatusResolved, MarkdownMappingStatusReopened:
			return true
		}
		return false
	case MarkdownMappingStatusResolved:
		switch next {
		case MarkdownMappingStatusReopened:
			return true
		}
		return false
	case MarkdownMappingStatusReopened:
		switch next {
		case MarkdownMappingStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownMapping) MoveTo(next MarkdownMappingStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown mapping %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.EndsAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownMapping) Label() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Title)
}

func (m *MarkdownMapping) NetValue() float64 {
	return math.Round((m.Cost-float64(m.BasketSize))*100) / 100
}

func (m *MarkdownMapping) Copy() *MarkdownMapping {
	return &MarkdownMapping{
		Code:       m.Code,
		Title:      m.Title,
		BasketSize: m.BasketSize,
		EndsAt:     m.EndsAt,
		Cost:       m.Cost,
		Summary:    m.Summary,
		Amount:     m.Amount,
		Status:     m.Status,
	}
}

func (m *MarkdownMapping) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewMarkdownMapping starts a markdown mapping in status open.
func NewMarkdownMapping(code string, title string) *MarkdownMapping {
	return &MarkdownMapping{
		Code:       code,
		Title:      title,
		BasketSize: 0,
		EndsAt:     0,
		Cost:       0.0,
		Summary:    "",
		Amount:     0.0,
		Status:     MarkdownMappingStatusOpen,
	}
}

// MarkdownMappingRule is a rule a markdown mapping must pass. Check returns its problems, or none.
type MarkdownMappingRule interface {
	Check(item *MarkdownMapping) []string
}

type MarkdownMappingBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ MarkdownMappingRule = (*MarkdownMappingBasketSizeRangeRule)(nil)

func (m *MarkdownMappingBasketSizeRangeRule) Check(item *MarkdownMapping) []string {
	value := item.BasketSize
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownMappingCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownMappingRule = (*MarkdownMappingCodeLengthRule)(nil)

func (m *MarkdownMappingCodeLengthRule) Check(item *MarkdownMapping) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownMappingAllowedTitleRule struct {
	Allowed []string
}

var _ MarkdownMappingRule = (*MarkdownMappingAllowedTitleRule)(nil)

func (m *MarkdownMappingAllowedTitleRule) Check(item *MarkdownMapping) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is missing", item.Title)}
	}
	return []string{}
}

type MarkdownMappingRequiredTitleRule struct {
	Message string
}

var _ MarkdownMappingRule = (*MarkdownMappingRequiredTitleRule)(nil)

func (m *MarkdownMappingRequiredTitleRule) Check(item *MarkdownMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownMappingValidator runs every rule of a markdown mapping.
type MarkdownMappingValidator struct {
	Rules []MarkdownMappingRule
}

func (m *MarkdownMappingValidator) Validate(item *MarkdownMapping) []string {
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

func (m *MarkdownMappingValidator) RequireValid(item *MarkdownMapping) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownMappingValidator) ValidateAll(items []*MarkdownMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownMappingValidator() *MarkdownMappingValidator {
	return &MarkdownMappingValidator{
		Rules: []MarkdownMappingRule{
			&MarkdownMappingBasketSizeRangeRule{Min: 255, Max: 255},
			&MarkdownMappingCodeLengthRule{MaxLength: 86400},
			&MarkdownMappingAllowedTitleRule{Allowed: []string{"global", "weighted"}},
			&MarkdownMappingRequiredTitleRule{Message: "markdown mapping needs an entry"},
		},
	}
}

// MarkdownMappingFactor is one step of the markdown mapping calculation.
type MarkdownMappingFactor interface {
	Describe() string
	Adjust(item *MarkdownMapping, value float64) float64
}

type CapMarkdownMappingAdjuster struct {
	Cap float64
}

var _ MarkdownMappingFactor = (*CapMarkdownMappingAdjuster)(nil)

func (c *CapMarkdownMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownMappingAdjuster) Adjust(item *MarkdownMapping, value float64) float64 {
	return min(value, c.Cap)
}

type MarkdownMappingCostOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownMappingFactor = (*MarkdownMappingCostOffsetAdjuster)(nil)

func (m *MarkdownMappingCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", m.Weight)
}

func (m *MarkdownMappingCostOffsetAdjuster) Adjust(item *MarkdownMapping, value float64) float64 {
	return value + item.Cost*m.Weight
}

type FlaggedMarkdownMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownMappingFactor = (*FlaggedMarkdownMappingAdjuster)(nil)

func (f *FlaggedMarkdownMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownMappingAdjuster) Adjust(item *MarkdownMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumMarkdownMappingAdjuster struct {
	Minimum float64
}

var _ MarkdownMappingFactor = (*MinimumMarkdownMappingAdjuster)(nil)

func (m *MinimumMarkdownMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownMappingAdjuster) Adjust(item *MarkdownMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingMarkdownMappingAdjuster struct {
	Step float64
}

var _ MarkdownMappingFactor = (*RoundingMarkdownMappingAdjuster)(nil)

func (r *RoundingMarkdownMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownMappingAdjuster) Adjust(item *MarkdownMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentMarkdownMappingAdjuster struct {
	Percent float64
}

var _ MarkdownMappingFactor = (*PercentMarkdownMappingAdjuster)(nil)

func (p *PercentMarkdownMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownMappingAdjuster) Adjust(item *MarkdownMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// MarkdownMappingEngine runs the markdown mapping steps in order and keeps a trace of each.
type MarkdownMappingEngine struct {
	Steps   []MarkdownMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownMappingEngine) Run(item *MarkdownMapping) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownMappingEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownMappingEngine) EvaluateAll(items []*MarkdownMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownMappingEngine(flagsValue *flags.Registry) *MarkdownMappingEngine {
	return &MarkdownMappingEngine{
		Steps: []MarkdownMappingFactor{
			&CapMarkdownMappingAdjuster{Cap: 26049.0},
			&MarkdownMappingCostOffsetAdjuster{Weight: 1.9},
			&FlaggedMarkdownMappingAdjuster{Flags: flagsValue, Flag: "markdown-mapping-capped", Percent: 6.0},
			&MinimumMarkdownMappingAdjuster{Minimum: 2.4},
			&RoundingMarkdownMappingAdjuster{Step: 5.0},
			&PercentMarkdownMappingAdjuster{Percent: -18.3},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 99554.9,
	}
}

// MarkdownMappingView how screens and exports show a markdown mapping.
type MarkdownMappingView struct {
	Code        string
	Title       string
	BasketSize  string
	EndsAt      string
	Cost        string
	Summary     string
	Amount      string
	StatusLabel string
}

func ToMarkdownMappingView(item *MarkdownMapping) *MarkdownMappingView {
	return &MarkdownMappingView{
		Code:        text.Truncate(item.Code, 80),
		Title:       text.Truncate(item.Title, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Summary:     text.Truncate(item.Summary, 120),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownMappingViews(items []*MarkdownMapping) []*MarkdownMappingView {
	views := []*MarkdownMappingView{}
	for _, item := range items {
		views = append(views, ToMarkdownMappingView(item))
	}
	return views
}

func SumMarkdownMappingView(view *MarkdownMappingView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedEndsAt) + parsedCost, nil
}

// MarkdownMappingReport totals of markdown mappings by title.
type MarkdownMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownMappingReport) Render() string {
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

func BuildMarkdownMappingReport(title string, items []*MarkdownMapping, clockValue clock.Clock) *MarkdownMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &MarkdownMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeMarkdownMapping runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownMapping() int {
	policyValue := retry.DefaultPolicy("markdown-mapping")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MarkdownMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// MarkdownMappingBudgetFit counts how many amounts fit in a budget of 47384.0, in order.
func MarkdownMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47384.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
