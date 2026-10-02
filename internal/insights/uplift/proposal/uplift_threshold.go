package proposal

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

// UpliftThresholdStatus where a uplift threshold is in its life cycle.
type UpliftThresholdStatus string

const (
	UpliftThresholdStatusOpen     UpliftThresholdStatus = "open"
	UpliftThresholdStatusInReview UpliftThresholdStatus = "in_review"
	UpliftThresholdStatusResolved UpliftThresholdStatus = "resolved"
	UpliftThresholdStatusReopened UpliftThresholdStatus = "reopened"
	UpliftThresholdStatusArchived UpliftThresholdStatus = "archived"
)

// UpliftThreshold is a uplift threshold. Its code is unique within a tenant.
type UpliftThreshold struct {
	Code     string
	Title    string
	Summary  string
	Category string
	Budget   float64
	Maximum  float64
	Margin   float64
	Quantity int
	Currency string
	Minimum  float64
	Cost     float64
	Status   UpliftThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftThreshold) IsTerminal() bool {
	switch u.Status {
	case UpliftThresholdStatusArchived:
		return true
	}
	return false
}

func (u *UpliftThreshold) CanMoveTo(next UpliftThresholdStatus) bool {
	switch u.Status {
	case UpliftThresholdStatusOpen:
		return next == UpliftThresholdStatusArchived
	case UpliftThresholdStatusInReview:
		return next == UpliftThresholdStatusArchived
	case UpliftThresholdStatusResolved:
		switch next {
		case UpliftThresholdStatusReopened:
			return true
		}
		return false
	case UpliftThresholdStatusReopened:
		switch next {
		case UpliftThresholdStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftThreshold) MoveTo(next UpliftThresholdStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift threshold %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftThreshold) Label() string {
	return fmt.Sprintf("%v (%v)", u.Code, u.Title)
}

func (u *UpliftThreshold) ProjectedTotal() float64 {
	return math.Round(u.Minimum*u.Margin*100) / 100
}

func (u *UpliftThreshold) Copy() *UpliftThreshold {
	return &UpliftThreshold{
		Code:     u.Code,
		Title:    u.Title,
		Summary:  u.Summary,
		Category: u.Category,
		Budget:   u.Budget,
		Maximum:  u.Maximum,
		Margin:   u.Margin,
		Quantity: u.Quantity,
		Currency: u.Currency,
		Minimum:  u.Minimum,
		Cost:     u.Cost,
		Status:   u.Status,
	}
}

func (u *UpliftThreshold) GroupKey() string {
	return text.Normalize(u.Category)
}

// NewUpliftThreshold starts a uplift threshold in status open.
func NewUpliftThreshold(code string, title string) *UpliftThreshold {
	return &UpliftThreshold{
		Code:     code,
		Title:    title,
		Summary:  "",
		Category: "",
		Budget:   0.0,
		Maximum:  0.0,
		Margin:   0.0,
		Quantity: 0,
		Currency: "",
		Minimum:  0.0,
		Cost:     0.0,
		Status:   UpliftThresholdStatusOpen,
	}
}

// UpliftThresholdRule is a rule a uplift threshold must pass. Check returns its problems, or none.
type UpliftThresholdRule interface {
	Check(item *UpliftThreshold) []string
}

type UpliftThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ UpliftThresholdRule = (*UpliftThresholdAllowedCodeRule)(nil)

func (u *UpliftThresholdAllowedCodeRule) Check(item *UpliftThreshold) []string {
	if len(u.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(u.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type UpliftThresholdRequiredSummaryRule struct {
	Message string
}

var _ UpliftThresholdRule = (*UpliftThresholdRequiredSummaryRule)(nil)

func (u *UpliftThresholdRequiredSummaryRule) Check(item *UpliftThreshold) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftThresholdRequiredCodeRule struct {
	Message string
}

var _ UpliftThresholdRule = (*UpliftThresholdRequiredCodeRule)(nil)

func (u *UpliftThresholdRequiredCodeRule) Check(item *UpliftThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftThresholdBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftThresholdRule = (*UpliftThresholdBudgetRangeRule)(nil)

func (u *UpliftThresholdBudgetRangeRule) Check(item *UpliftThreshold) []string {
	value := item.Budget
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, u.Max))
	}
	return problems
}

// UpliftThresholdValidator runs every rule of a uplift threshold.
type UpliftThresholdValidator struct {
	Rules []UpliftThresholdRule
}

func (u *UpliftThresholdValidator) Validate(item *UpliftThreshold) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftThresholdValidator) RequireValid(item *UpliftThreshold) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftThresholdValidator) ValidateAll(items []*UpliftThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftThresholdValidator() *UpliftThresholdValidator {
	return &UpliftThresholdValidator{
		Rules: []UpliftThresholdRule{
			&UpliftThresholdAllowedCodeRule{Allowed: []string{"default"}},
			&UpliftThresholdRequiredSummaryRule{Message: "uplift threshold needs a value"},
			&UpliftThresholdRequiredCodeRule{Message: "uplift threshold needs an entry"},
			&UpliftThresholdBudgetRangeRule{Min: 0.9, Max: 2923.2},
		},
	}
}

// UpliftThresholdAdjuster is one step of the uplift threshold calculation.
type UpliftThresholdAdjuster interface {
	Describe() string
	Adjust(item *UpliftThreshold, value float64) float64
}

type PercentUpliftThresholdAdjuster struct {
	Percent float64
}

var _ UpliftThresholdAdjuster = (*PercentUpliftThresholdAdjuster)(nil)

func (p *PercentUpliftThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftThresholdAdjuster) Adjust(item *UpliftThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumUpliftThresholdAdjuster struct {
	Minimum float64
}

var _ UpliftThresholdAdjuster = (*MinimumUpliftThresholdAdjuster)(nil)

func (m *MinimumUpliftThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftThresholdAdjuster) Adjust(item *UpliftThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryUpliftThresholdAdjuster struct {
	Factors map[string]float64
}

var _ UpliftThresholdAdjuster = (*CategoryUpliftThresholdAdjuster)(nil)

func (c *CategoryUpliftThresholdAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryUpliftThresholdAdjuster) Adjust(item *UpliftThreshold, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type UpliftThresholdCostOffsetAdjuster struct {
	Weight float64
}

var _ UpliftThresholdAdjuster = (*UpliftThresholdCostOffsetAdjuster)(nil)

func (u *UpliftThresholdCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", u.Weight)
}

func (u *UpliftThresholdCostOffsetAdjuster) Adjust(item *UpliftThreshold, value float64) float64 {
	return value + item.Cost*u.Weight
}

// UpliftThresholdEngine runs the uplift threshold steps in order and keeps a trace of each.
type UpliftThresholdEngine struct {
	Steps   []UpliftThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftThresholdEngine) Price(item *UpliftThreshold) float64 {
	current := item.ProjectedTotal()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftThresholdEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftThresholdEngine) EvaluateAll(items []*UpliftThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Price(item)
	}
	return results
}

func DefaultUpliftThresholdEngine() *UpliftThresholdEngine {
	return &UpliftThresholdEngine{
		Steps: []UpliftThresholdAdjuster{
			&PercentUpliftThresholdAdjuster{Percent: -18.0},
			&MinimumUpliftThresholdAdjuster{Minimum: 17.1},
			&CategoryUpliftThresholdAdjuster{
				Factors: map[string]float64{"east": 1.15, "north": 1.21, "west": 1.0},
			},
			&UpliftThresholdCostOffsetAdjuster{Weight: 1.34},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 33371.9,
	}
}

// UpliftThresholdReport totals of uplift thresholds by category.
type UpliftThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftThresholdReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftThresholdReport(title string, items []*UpliftThreshold, clockValue clock.Clock) *UpliftThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &UpliftThresholdReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func UpliftThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeUpliftThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// UpliftThresholdBudgetFit counts how many amounts fit in a budget of 34406.0, in order.
func UpliftThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34406.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
