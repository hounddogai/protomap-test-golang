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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualCurbsideVarianceStatus where a manual curbside variance is in its life cycle.
type ManualCurbsideVarianceStatus string

const (
	ManualCurbsideVarianceStatusOpen     ManualCurbsideVarianceStatus = "open"
	ManualCurbsideVarianceStatusInReview ManualCurbsideVarianceStatus = "in_review"
	ManualCurbsideVarianceStatusResolved ManualCurbsideVarianceStatus = "resolved"
	ManualCurbsideVarianceStatusReopened ManualCurbsideVarianceStatus = "reopened"
	ManualCurbsideVarianceStatusArchived ManualCurbsideVarianceStatus = "archived"
)

// ManualCurbsideVariance is a manual curbside variance. Its code is unique within a tenant.
type ManualCurbsideVariance struct {
	Code      string
	Name      string
	Priority  int
	UnitPrice float64
	Score     float64
	Brand     string
	Status    ManualCurbsideVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualCurbsideVariance) IsTerminal() bool {
	switch m.Status {
	case ManualCurbsideVarianceStatusArchived:
		return true
	}
	return false
}

func (m *ManualCurbsideVariance) CanMoveTo(next ManualCurbsideVarianceStatus) bool {
	switch m.Status {
	case ManualCurbsideVarianceStatusOpen:
		return next == ManualCurbsideVarianceStatusArchived
	case ManualCurbsideVarianceStatusInReview:
		return next == ManualCurbsideVarianceStatusResolved
	case ManualCurbsideVarianceStatusResolved:
		return next == ManualCurbsideVarianceStatusArchived
	case ManualCurbsideVarianceStatusReopened:
		return next == ManualCurbsideVarianceStatusArchived
	}
	return false
}

func (m *ManualCurbsideVariance) MoveTo(next ManualCurbsideVarianceStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual curbside variance %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualCurbsideVariance) Label() string {
	return fmt.Sprintf("%v %v", "manual curbside variance", m.Code)
}

func (m *ManualCurbsideVariance) NetTotal() float64 {
	return math.Round(m.UnitPrice*float64(m.Priority)*100) / 100
}

func (m *ManualCurbsideVariance) Copy() *ManualCurbsideVariance {
	return &ManualCurbsideVariance{
		Code:      m.Code,
		Name:      m.Name,
		Priority:  m.Priority,
		UnitPrice: m.UnitPrice,
		Score:     m.Score,
		Brand:     m.Brand,
		Status:    m.Status,
	}
}

func (m *ManualCurbsideVariance) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualCurbsideVariance starts a manual curbside variance in status open.
func NewManualCurbsideVariance(code string, name string) *ManualCurbsideVariance {
	return &ManualCurbsideVariance{
		Code:      code,
		Name:      name,
		Priority:  0,
		UnitPrice: 0.0,
		Score:     0.0,
		Brand:     "",
		Status:    ManualCurbsideVarianceStatusOpen,
	}
}

// ManualCurbsideVarianceRule is a rule a manual curbside variance must pass. Check returns its problems, or
// none.
type ManualCurbsideVarianceRule interface {
	Check(item *ManualCurbsideVariance) []string
}

type ManualCurbsideVariancePriorityRangeRule struct {
	Min int
	Max int
}

var _ ManualCurbsideVarianceRule = (*ManualCurbsideVariancePriorityRangeRule)(nil)

func (m *ManualCurbsideVariancePriorityRangeRule) Check(item *ManualCurbsideVariance) []string {
	value := item.Priority
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, m.Max))
	}
	return problems
}

type ManualCurbsideVarianceCodePrefixRule struct {
	Prefix string
}

var _ ManualCurbsideVarianceRule = (*ManualCurbsideVarianceCodePrefixRule)(nil)

func (m *ManualCurbsideVarianceCodePrefixRule) Check(item *ManualCurbsideVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualCurbsideVarianceRequiredNameRule struct {
	Message string
}

var _ ManualCurbsideVarianceRule = (*ManualCurbsideVarianceRequiredNameRule)(nil)

func (m *ManualCurbsideVarianceRequiredNameRule) Check(item *ManualCurbsideVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualCurbsideVarianceValidator runs every rule of a manual curbside variance.
type ManualCurbsideVarianceValidator struct {
	Rules []ManualCurbsideVarianceRule
}

func (m *ManualCurbsideVarianceValidator) Validate(item *ManualCurbsideVariance) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualCurbsideVarianceValidator) RequireValid(item *ManualCurbsideVariance) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualCurbsideVarianceValidator) ValidateAll(items []*ManualCurbsideVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualCurbsideVarianceValidator() *ManualCurbsideVarianceValidator {
	return &ManualCurbsideVarianceValidator{
		Rules: []ManualCurbsideVarianceRule{
			&ManualCurbsideVariancePriorityRangeRule{Min: 32, Max: 120},
			&ManualCurbsideVarianceCodePrefixRule{Prefix: "ACM"},
			&ManualCurbsideVarianceRequiredNameRule{Message: "manual curbside variance needs this field"},
		},
	}
}

// ManualCurbsideVarianceStep is one step of the manual curbside variance calculation.
type ManualCurbsideVarianceStep interface {
	Describe() string
	Adjust(item *ManualCurbsideVariance, value float64) float64
}

type CapManualCurbsideVarianceAdjuster struct {
	Cap float64
}

var _ ManualCurbsideVarianceStep = (*CapManualCurbsideVarianceAdjuster)(nil)

func (c *CapManualCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualCurbsideVarianceAdjuster) Adjust(item *ManualCurbsideVariance, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumManualCurbsideVarianceAdjuster struct {
	Minimum float64
}

var _ ManualCurbsideVarianceStep = (*MinimumManualCurbsideVarianceAdjuster)(nil)

func (m *MinimumManualCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualCurbsideVarianceAdjuster) Adjust(item *ManualCurbsideVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingManualCurbsideVarianceAdjuster struct {
	Step float64
}

var _ ManualCurbsideVarianceStep = (*RoundingManualCurbsideVarianceAdjuster)(nil)

func (r *RoundingManualCurbsideVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualCurbsideVarianceAdjuster) Adjust(item *ManualCurbsideVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ManualCurbsideVarianceScoreOffsetAdjuster struct {
	Weight float64
}

var _ ManualCurbsideVarianceStep = (*ManualCurbsideVarianceScoreOffsetAdjuster)(nil)

func (m *ManualCurbsideVarianceScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", m.Weight)
}

func (m *ManualCurbsideVarianceScoreOffsetAdjuster) Adjust(item *ManualCurbsideVariance, value float64) float64 {
	return value + item.Score*m.Weight
}

// ManualCurbsideVarianceEngine runs the manual curbside variance steps in order and keeps a trace of each.
type ManualCurbsideVarianceEngine struct {
	Steps   []ManualCurbsideVarianceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualCurbsideVarianceEngine) Run(item *ManualCurbsideVariance) float64 {
	current := item.NetTotal()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualCurbsideVarianceEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualCurbsideVarianceEngine) EvaluateAll(items []*ManualCurbsideVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualCurbsideVarianceEngine() *ManualCurbsideVarianceEngine {
	return &ManualCurbsideVarianceEngine{
		Steps: []ManualCurbsideVarianceStep{
			&CapManualCurbsideVarianceAdjuster{Cap: 25839.0},
			&MinimumManualCurbsideVarianceAdjuster{Minimum: 6.5},
			&RoundingManualCurbsideVarianceAdjuster{Step: 0.5},
			&ManualCurbsideVarianceScoreOffsetAdjuster{Weight: 1.19},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 14081.3,
	}
}

// ManualCurbsideVarianceView how screens and exports show a manual curbside variance.
type ManualCurbsideVarianceView struct {
	Code         string
	Name         string
	PriorityText string
	UnitPrice    string
	Score        string
	BrandText    string
	StatusLabel  string
}

func ToManualCurbsideVarianceView(item *ManualCurbsideVariance) *ManualCurbsideVarianceView {
	return &ManualCurbsideVarianceView{
		Code:         item.Code,
		Name:         item.Name,
		PriorityText: strconv.Itoa(item.Priority),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		BrandText:    item.Brand,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualCurbsideVarianceViews(items []*ManualCurbsideVariance) []*ManualCurbsideVarianceView {
	views := []*ManualCurbsideVarianceView{}
	for _, item := range items {
		views = append(views, ToManualCurbsideVarianceView(item))
	}
	return views
}

func SumManualCurbsideVarianceView(view *ManualCurbsideVarianceView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedPriority) + parsedUnitPrice + parsedScore, nil
}

// ManualCurbsideVarianceReport totals of manual curbside variances by name.
type ManualCurbsideVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualCurbsideVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualCurbsideVarianceReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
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

func BuildManualCurbsideVarianceReport(title string, items []*ManualCurbsideVariance, clockValue clock.Clock) *ManualCurbsideVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ManualCurbsideVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ManualCurbsideVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func ManualCurbsideVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
