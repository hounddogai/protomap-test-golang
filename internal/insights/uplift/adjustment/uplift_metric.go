package adjustment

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

// UpliftMetricStatus where a uplift metric is in its life cycle.
type UpliftMetricStatus string

const (
	UpliftMetricStatusDraft     UpliftMetricStatus = "draft"
	UpliftMetricStatusPending   UpliftMetricStatus = "pending"
	UpliftMetricStatusActive    UpliftMetricStatus = "active"
	UpliftMetricStatusSuspended UpliftMetricStatus = "suspended"
	UpliftMetricStatusClosed    UpliftMetricStatus = "closed"
)

// UpliftMetric is a uplift metric as the uplift team keeps it.
type UpliftMetric struct {
	Code   string
	Label  string
	Notes  string
	Tags   []string
	Amount float64
	Status UpliftMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftMetric) IsTerminal() bool {
	switch u.Status {
	case UpliftMetricStatusClosed:
		return true
	}
	return false
}

func (u *UpliftMetric) CanMoveTo(next UpliftMetricStatus) bool {
	switch u.Status {
	case UpliftMetricStatusDraft:
		return next == UpliftMetricStatusPending || next == UpliftMetricStatusActive
	case UpliftMetricStatusPending:
		switch next {
		case UpliftMetricStatusActive:
			return true
		}
		return false
	case UpliftMetricStatusActive:
		return next == UpliftMetricStatusSuspended || next == UpliftMetricStatusClosed
	case UpliftMetricStatusSuspended:
		switch next {
		case UpliftMetricStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftMetric) MoveTo(next UpliftMetricStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift metric %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftMetric) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", u.Code, u.Label)
}

func (u *UpliftMetric) HasTag(tag string) bool {
	for _, candidate := range u.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (u *UpliftMetric) MeasuredValue() float64 {
	return u.Amount
}

func (u *UpliftMetric) Copy() *UpliftMetric {
	return &UpliftMetric{
		Code:   u.Code,
		Label:  u.Label,
		Notes:  u.Notes,
		Tags:   u.Tags,
		Amount: u.Amount,
		Status: u.Status,
	}
}

func (u *UpliftMetric) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftMetric starts a uplift metric in status draft.
func NewUpliftMetric(code string, label string) *UpliftMetric {
	return &UpliftMetric{
		Code:   code,
		Label:  label,
		Notes:  "",
		Tags:   []string{},
		Amount: 0.0,
		Status: UpliftMetricStatusDraft,
	}
}

// UpliftMetricRule is a rule a uplift metric must pass. Check returns its problems, or none.
type UpliftMetricRule interface {
	Check(item *UpliftMetric) []string
}

type UpliftMetricLabelLengthRule struct {
	MaxLength int
}

var _ UpliftMetricRule = (*UpliftMetricLabelLengthRule)(nil)

func (u *UpliftMetricLabelLengthRule) Check(item *UpliftMetric) []string {
	size := len(item.Label)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftMetricAllowedNotesRule struct {
	Allowed []string
}

var _ UpliftMetricRule = (*UpliftMetricAllowedNotesRule)(nil)

func (u *UpliftMetricAllowedNotesRule) Check(item *UpliftMetric) []string {
	if len(u.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(u.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is above maximum", item.Notes)}
	}
	return []string{}
}

type UpliftMetricNotesLengthRule struct {
	MaxLength int
}

var _ UpliftMetricRule = (*UpliftMetricNotesLengthRule)(nil)

func (u *UpliftMetricNotesLengthRule) Check(item *UpliftMetric) []string {
	size := len(item.Notes)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftMetricValidator runs every rule of a uplift metric.
type UpliftMetricValidator struct {
	Rules []UpliftMetricRule
}

func (u *UpliftMetricValidator) Validate(item *UpliftMetric) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftMetricValidator) RequireValid(item *UpliftMetric) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftMetricValidator) ValidateAll(items []*UpliftMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftMetricValidator() *UpliftMetricValidator {
	return &UpliftMetricValidator{
		Rules: []UpliftMetricRule{
			&UpliftMetricLabelLengthRule{MaxLength: 64},
			&UpliftMetricAllowedNotesRule{Allowed: []string{}},
			&UpliftMetricNotesLengthRule{MaxLength: 3600},
		},
	}
}

// UpliftMetricFactor is one step of the uplift metric calculation.
type UpliftMetricFactor interface {
	Describe() string
	Adjust(item *UpliftMetric, value float64) float64
}

type UpliftMetricAmountOffsetAdjuster struct {
	Weight float64
}

var _ UpliftMetricFactor = (*UpliftMetricAmountOffsetAdjuster)(nil)

func (u *UpliftMetricAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", u.Weight)
}

func (u *UpliftMetricAmountOffsetAdjuster) Adjust(item *UpliftMetric, value float64) float64 {
	return value + item.Amount*u.Weight
}

type RoundingUpliftMetricAdjuster struct {
	Step float64
}

var _ UpliftMetricFactor = (*RoundingUpliftMetricAdjuster)(nil)

func (r *RoundingUpliftMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftMetricAdjuster) Adjust(item *UpliftMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapUpliftMetricAdjuster struct {
	Cap float64
}

var _ UpliftMetricFactor = (*CapUpliftMetricAdjuster)(nil)

func (c *CapUpliftMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftMetricAdjuster) Adjust(item *UpliftMetric, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumUpliftMetricAdjuster struct {
	Minimum float64
}

var _ UpliftMetricFactor = (*MinimumUpliftMetricAdjuster)(nil)

func (m *MinimumUpliftMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftMetricAdjuster) Adjust(item *UpliftMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredUpliftMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftMetricFactor = (*TieredUpliftMetricAdjuster)(nil)

func (tuma *TieredUpliftMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuma.Bounds))
}

func (tuma *TieredUpliftMetricAdjuster) Adjust(item *UpliftMetric, value float64) float64 {
	for index := range len(tuma.Bounds) {
		if value <= tuma.Bounds[index] && index < len(tuma.Rates) {
			return value * tuma.Rates[index]
		}
	}
	return value
}

type PercentUpliftMetricAdjuster struct {
	Percent float64
}

var _ UpliftMetricFactor = (*PercentUpliftMetricAdjuster)(nil)

func (p *PercentUpliftMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftMetricAdjuster) Adjust(item *UpliftMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// UpliftMetricEngine runs the uplift metric steps in order and keeps a trace of each.
type UpliftMetricEngine struct {
	Steps   []UpliftMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftMetricEngine) Run(item *UpliftMetric) float64 {
	current := item.MeasuredValue()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftMetricEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftMetricEngine) EvaluateAll(items []*UpliftMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftMetricEngine() *UpliftMetricEngine {
	return &UpliftMetricEngine{
		Steps: []UpliftMetricFactor{
			&UpliftMetricAmountOffsetAdjuster{Weight: 0.55},
			&RoundingUpliftMetricAdjuster{Step: 5.0},
			&CapUpliftMetricAdjuster{Cap: 16833.0},
			&MinimumUpliftMetricAdjuster{Minimum: 6.8},
			&TieredUpliftMetricAdjuster{
				Bounds: []float64{201.0, 3859.0, 5489.0, 7592.0},
				Rates:  []float64{0.9, 1.14, 1.19, 1.18},
			},
			&PercentUpliftMetricAdjuster{Percent: 7.9},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 19364.8,
	}
}

// UpliftMetricView how screens and exports show a uplift metric.
type UpliftMetricView struct {
	Code        string
	LabelText   string
	NotesText   string
	Amount      string
	StatusLabel string
}

func ToUpliftMetricView(item *UpliftMetric) *UpliftMetricView {
	return &UpliftMetricView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 120),
		NotesText:   text.Truncate(item.Notes, 120),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftMetricViews(items []*UpliftMetric) []*UpliftMetricView {
	views := []*UpliftMetricView{}
	for _, item := range items {
		views = append(views, ToUpliftMetricView(item))
	}
	return views
}

func SumUpliftMetricView(view *UpliftMetricView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// UpliftMetricReport totals of uplift metrics by label.
type UpliftMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftMetricReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"label", "count", "total", "share"})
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

func BuildUpliftMetricReport(title string, items []*UpliftMetric, clockValue clock.Clock) *UpliftMetricReport {
	groups := collections.GroupBy(items, func(entry *UpliftMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *UpliftMetric) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &UpliftMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// UpliftMetricBudgetFit counts how many amounts fit in a budget of 72880.0, in order.
func UpliftMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72880.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeUpliftMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyUpliftMetric names the band a uplift metric score falls in.
func ClassifyUpliftMetric(score float64) string {
	if score < 26.6 {
		return "watch"
	}
	if score < 69.9 {
		return "medium"
	}
	if score < 85.3 {
		return "low"
	}
	return "minimal"
}
