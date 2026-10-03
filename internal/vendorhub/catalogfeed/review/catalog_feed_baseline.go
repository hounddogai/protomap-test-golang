package review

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

// CatalogFeedBaselineStatus where a catalog feed baseline is in its life cycle.
type CatalogFeedBaselineStatus string

const (
	CatalogFeedBaselineStatusCreated   CatalogFeedBaselineStatus = "created"
	CatalogFeedBaselineStatusValidated CatalogFeedBaselineStatus = "validated"
	CatalogFeedBaselineStatusPublished CatalogFeedBaselineStatus = "published"
	CatalogFeedBaselineStatusRetired   CatalogFeedBaselineStatus = "retired"
)

// CatalogFeedBaseline is the record of a catalog feed baseline and its current status.
type CatalogFeedBaseline struct {
	Code     string
	Label    string
	OwnerID  string
	SKU      string
	Title    string
	Quantity int
	Status   CatalogFeedBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedBaseline) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedBaselineStatusRetired:
		return true
	}
	return false
}

func (c *CatalogFeedBaseline) CanMoveTo(next CatalogFeedBaselineStatus) bool {
	switch c.Status {
	case CatalogFeedBaselineStatusCreated:
		return next == CatalogFeedBaselineStatusValidated || next == CatalogFeedBaselineStatusRetired
	case CatalogFeedBaselineStatusValidated:
		return next == CatalogFeedBaselineStatusPublished
	case CatalogFeedBaselineStatusPublished:
		switch next {
		case CatalogFeedBaselineStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedBaseline) MoveTo(next CatalogFeedBaselineStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed baseline %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CatalogFeedBaseline) MeasuredValue() float64 {
	return float64(c.Quantity)
}

func (c *CatalogFeedBaseline) Copy() *CatalogFeedBaseline {
	return &CatalogFeedBaseline{
		Code:     c.Code,
		Label:    c.Label,
		OwnerID:  c.OwnerID,
		SKU:      c.SKU,
		Title:    c.Title,
		Quantity: c.Quantity,
		Status:   c.Status,
	}
}

func (c *CatalogFeedBaseline) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedBaseline starts a catalog feed baseline in status created.
func NewCatalogFeedBaseline(code string, label string) *CatalogFeedBaseline {
	return &CatalogFeedBaseline{
		Code:     code,
		Label:    label,
		OwnerID:  "",
		SKU:      "",
		Title:    "",
		Quantity: 0,
		Status:   CatalogFeedBaselineStatusCreated,
	}
}

// CatalogFeedBaselineRule is a rule a catalog feed baseline must pass. Check returns its problems, or none.
type CatalogFeedBaselineRule interface {
	Check(item *CatalogFeedBaseline) []string
}

type CatalogFeedBaselineRequiredLabelRule struct {
	Message string
}

var _ CatalogFeedBaselineRule = (*CatalogFeedBaselineRequiredLabelRule)(nil)

func (c *CatalogFeedBaselineRequiredLabelRule) Check(item *CatalogFeedBaseline) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedBaselineSKULengthRule struct {
	MaxLength int
}

var _ CatalogFeedBaselineRule = (*CatalogFeedBaselineSKULengthRule)(nil)

func (c *CatalogFeedBaselineSKULengthRule) Check(item *CatalogFeedBaseline) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedBaselineRequiredSKURule struct {
	Message string
}

var _ CatalogFeedBaselineRule = (*CatalogFeedBaselineRequiredSKURule)(nil)

func (c *CatalogFeedBaselineRequiredSKURule) Check(item *CatalogFeedBaseline) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedBaselineLabelLengthRule struct {
	MaxLength int
}

var _ CatalogFeedBaselineRule = (*CatalogFeedBaselineLabelLengthRule)(nil)

func (c *CatalogFeedBaselineLabelLengthRule) Check(item *CatalogFeedBaseline) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedBaselineValidator runs every rule of a catalog feed baseline.
type CatalogFeedBaselineValidator struct {
	Rules []CatalogFeedBaselineRule
}

func (c *CatalogFeedBaselineValidator) Validate(item *CatalogFeedBaseline) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CatalogFeedBaselineValidator) RequireValid(item *CatalogFeedBaseline) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedBaselineValidator) ValidateAll(items []*CatalogFeedBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedBaselineValidator() *CatalogFeedBaselineValidator {
	return &CatalogFeedBaselineValidator{
		Rules: []CatalogFeedBaselineRule{
			&CatalogFeedBaselineRequiredLabelRule{Message: "catalog feed baseline needs this field"},
			&CatalogFeedBaselineSKULengthRule{MaxLength: 86400},
			&CatalogFeedBaselineRequiredSKURule{Message: "catalog feed baseline needs a value"},
			&CatalogFeedBaselineLabelLengthRule{MaxLength: 3600},
		},
	}
}

// CatalogFeedBaselineStep is one step of the catalog feed baseline calculation.
type CatalogFeedBaselineStep interface {
	Describe() string
	Adjust(item *CatalogFeedBaseline, value float64) float64
}

type PercentCatalogFeedBaselineAdjuster struct {
	Percent float64
}

var _ CatalogFeedBaselineStep = (*PercentCatalogFeedBaselineAdjuster)(nil)

func (p *PercentCatalogFeedBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedBaselineAdjuster) Adjust(item *CatalogFeedBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelCatalogFeedBaselineAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedBaselineStep = (*LabelCatalogFeedBaselineAdjuster)(nil)

func (l *LabelCatalogFeedBaselineAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCatalogFeedBaselineAdjuster) Adjust(item *CatalogFeedBaseline, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCatalogFeedBaselineAdjuster struct {
	Cap float64
}

var _ CatalogFeedBaselineStep = (*CapCatalogFeedBaselineAdjuster)(nil)

func (c *CapCatalogFeedBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedBaselineAdjuster) Adjust(item *CatalogFeedBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type CatalogFeedBaselineQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedBaselineStep = (*CatalogFeedBaselineQuantityOffsetAdjuster)(nil)

func (c *CatalogFeedBaselineQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CatalogFeedBaselineQuantityOffsetAdjuster) Adjust(item *CatalogFeedBaseline, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type MinimumCatalogFeedBaselineAdjuster struct {
	Minimum float64
}

var _ CatalogFeedBaselineStep = (*MinimumCatalogFeedBaselineAdjuster)(nil)

func (m *MinimumCatalogFeedBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedBaselineAdjuster) Adjust(item *CatalogFeedBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCatalogFeedBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedBaselineStep = (*TieredCatalogFeedBaselineAdjuster)(nil)

func (tcfba *TieredCatalogFeedBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfba.Bounds))
}

func (tcfba *TieredCatalogFeedBaselineAdjuster) Adjust(item *CatalogFeedBaseline, value float64) float64 {
	for index := range len(tcfba.Bounds) {
		if value <= tcfba.Bounds[index] && index < len(tcfba.Rates) {
			return value * tcfba.Rates[index]
		}
	}
	return value
}

// CatalogFeedBaselineEngine runs the catalog feed baseline steps in order and keeps a trace of each.
type CatalogFeedBaselineEngine struct {
	Steps   []CatalogFeedBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedBaselineEngine) Compute(item *CatalogFeedBaseline) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CatalogFeedBaselineEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedBaselineEngine) EvaluateAll(items []*CatalogFeedBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCatalogFeedBaselineEngine() *CatalogFeedBaselineEngine {
	return &CatalogFeedBaselineEngine{
		Steps: []CatalogFeedBaselineStep{
			&PercentCatalogFeedBaselineAdjuster{Percent: -15.8},
			&LabelCatalogFeedBaselineAdjuster{
				Factors: map[string]float64{"east": 1.31, "west": 0.73, "north": 1.4},
			},
			&CapCatalogFeedBaselineAdjuster{Cap: 28586.0},
			&CatalogFeedBaselineQuantityOffsetAdjuster{Weight: 1.07},
			&MinimumCatalogFeedBaselineAdjuster{Minimum: 12.6},
			&TieredCatalogFeedBaselineAdjuster{
				Bounds: []float64{490.0, 1263.0, 3510.0, 6157.0},
				Rates:  []float64{1.03, 1.11, 0.87, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 88580.5,
	}
}

// CatalogFeedBaselineView how screens and exports show a catalog feed baseline.
type CatalogFeedBaselineView struct {
	Code         string
	Label        string
	OwnerIDText  string
	SKU          string
	Title        string
	QuantityText string
	StatusLabel  string
}

func ToCatalogFeedBaselineView(item *CatalogFeedBaseline) *CatalogFeedBaselineView {
	return &CatalogFeedBaselineView{
		Code:         text.Truncate(item.Code, 80),
		Label:        text.Truncate(item.Label, 64),
		OwnerIDText:  item.OwnerID,
		SKU:          item.SKU,
		Title:        item.Title,
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedBaselineViews(items []*CatalogFeedBaseline) []*CatalogFeedBaselineView {
	views := []*CatalogFeedBaselineView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedBaselineView(item))
	}
	return views
}

func SumCatalogFeedBaselineView(view *CatalogFeedBaselineView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// CatalogFeedBaselineReport totals of catalog feed baselines by label.
type CatalogFeedBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedBaselineReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCatalogFeedBaselineReport(title string, items []*CatalogFeedBaseline, clockValue clock.Clock) *CatalogFeedBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &CatalogFeedBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CatalogFeedBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCatalogFeedBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CatalogFeedBaselineBudgetFit counts how many amounts fit in a budget of 99160.0, in order.
func CatalogFeedBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99160.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
