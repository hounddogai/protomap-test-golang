package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachSummaryStatus where a outreach summary is in its life cycle.
type OutreachSummaryStatus string

const (
	OutreachSummaryStatusOpen     OutreachSummaryStatus = "open"
	OutreachSummaryStatusInReview OutreachSummaryStatus = "in_review"
	OutreachSummaryStatusResolved OutreachSummaryStatus = "resolved"
	OutreachSummaryStatusReopened OutreachSummaryStatus = "reopened"
	OutreachSummaryStatusArchived OutreachSummaryStatus = "archived"
)

// OutreachSummary is a outreach summary. Its code is unique within a tenant.
type OutreachSummary struct {
	Code      string
	Title     string
	Active    bool
	Visible   bool
	PackSize  int
	Minimum   float64
	Region    string
	ExpiresAt int
	Capacity  int
	Cost      float64
	Ratio     float64
	Status    OutreachSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachSummary) IsTerminal() bool {
	switch o.Status {
	case OutreachSummaryStatusArchived:
		return true
	}
	return false
}

func (o *OutreachSummary) CanMoveTo(next OutreachSummaryStatus) bool {
	switch o.Status {
	case OutreachSummaryStatusOpen:
		switch next {
		case OutreachSummaryStatusArchived:
			return true
		}
		return false
	case OutreachSummaryStatusInReview:
		return next == OutreachSummaryStatusReopened
	case OutreachSummaryStatusResolved:
		switch next {
		case OutreachSummaryStatusArchived:
			return true
		}
		return false
	case OutreachSummaryStatusReopened:
		switch next {
		case OutreachSummaryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachSummary) MoveTo(next OutreachSummaryStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach summary %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachSummary) Label() string {
	return fmt.Sprintf("%v %v", "outreach summary", o.Code)
}

func (o *OutreachSummary) ProjectedValue() float64 {
	return math.Round((float64(o.PackSize)-float64(o.Capacity))*100) / 100
}

func (o *OutreachSummary) Copy() *OutreachSummary {
	return &OutreachSummary{
		Code:      o.Code,
		Title:     o.Title,
		Active:    o.Active,
		Visible:   o.Visible,
		PackSize:  o.PackSize,
		Minimum:   o.Minimum,
		Region:    o.Region,
		ExpiresAt: o.ExpiresAt,
		Capacity:  o.Capacity,
		Cost:      o.Cost,
		Ratio:     o.Ratio,
		Status:    o.Status,
	}
}

func (o *OutreachSummary) GroupKey() string {
	return text.Normalize(o.Region)
}

// NewOutreachSummary starts a outreach summary in status open.
func NewOutreachSummary(code string, title string) *OutreachSummary {
	return &OutreachSummary{
		Code:      code,
		Title:     title,
		Active:    false,
		Visible:   false,
		PackSize:  0,
		Minimum:   0.0,
		Region:    "",
		ExpiresAt: 0,
		Capacity:  0,
		Cost:      0.0,
		Ratio:     0.0,
		Status:    OutreachSummaryStatusOpen,
	}
}

// OutreachSummaryRule is a rule a outreach summary must pass. Check returns its problems, or none.
type OutreachSummaryRule interface {
	Check(item *OutreachSummary) []string
}

type OutreachSummaryExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ OutreachSummaryRule = (*OutreachSummaryExpiresAtRangeRule)(nil)

func (o *OutreachSummaryExpiresAtRangeRule) Check(item *OutreachSummary) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachSummaryMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachSummaryRule = (*OutreachSummaryMinimumRangeRule)(nil)

func (o *OutreachSummaryMinimumRangeRule) Check(item *OutreachSummary) []string {
	value := item.Minimum
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachSummaryTitleLengthRule struct {
	MaxLength int
}

var _ OutreachSummaryRule = (*OutreachSummaryTitleLengthRule)(nil)

func (o *OutreachSummaryTitleLengthRule) Check(item *OutreachSummary) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachSummaryCapacityRangeRule struct {
	Min int
	Max int
}

var _ OutreachSummaryRule = (*OutreachSummaryCapacityRangeRule)(nil)

func (o *OutreachSummaryCapacityRangeRule) Check(item *OutreachSummary) []string {
	value := item.Capacity
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OutreachSummaryValidator runs every rule of a outreach summary.
type OutreachSummaryValidator struct {
	Rules []OutreachSummaryRule
}

func (o *OutreachSummaryValidator) Validate(item *OutreachSummary) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachSummaryValidator) RequireValid(item *OutreachSummary) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachSummaryValidator) ValidateAll(items []*OutreachSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachSummaryValidator() *OutreachSummaryValidator {
	return &OutreachSummaryValidator{
		Rules: []OutreachSummaryRule{
			&OutreachSummaryExpiresAtRangeRule{Min: 255, Max: 1000},
			&OutreachSummaryMinimumRangeRule{Min: 3.2, Max: 2248.1},
			&OutreachSummaryTitleLengthRule{MaxLength: 80},
			&OutreachSummaryCapacityRangeRule{Min: 32, Max: 64},
		},
	}
}

// OutreachSummaryStep is one step of the outreach summary calculation.
type OutreachSummaryStep interface {
	Describe() string
	Adjust(item *OutreachSummary, value float64) float64
}

type RegionOutreachSummaryAdjuster struct {
	Factors map[string]float64
}

var _ OutreachSummaryStep = (*RegionOutreachSummaryAdjuster)(nil)

func (r *RegionOutreachSummaryAdjuster) Describe() string {
	return "by region"
}

func (r *RegionOutreachSummaryAdjuster) Adjust(item *OutreachSummary, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumOutreachSummaryAdjuster struct {
	Minimum float64
}

var _ OutreachSummaryStep = (*MinimumOutreachSummaryAdjuster)(nil)

func (m *MinimumOutreachSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachSummaryAdjuster) Adjust(item *OutreachSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OutreachSummaryMinimumOffsetAdjuster struct {
	Weight float64
}

var _ OutreachSummaryStep = (*OutreachSummaryMinimumOffsetAdjuster)(nil)

func (o *OutreachSummaryMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", o.Weight)
}

func (o *OutreachSummaryMinimumOffsetAdjuster) Adjust(item *OutreachSummary, value float64) float64 {
	return value + item.Minimum*o.Weight
}

type TieredOutreachSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachSummaryStep = (*TieredOutreachSummaryAdjuster)(nil)

func (tosa *TieredOutreachSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tosa.Bounds))
}

func (tosa *TieredOutreachSummaryAdjuster) Adjust(item *OutreachSummary, value float64) float64 {
	for index := range len(tosa.Bounds) {
		if value <= tosa.Bounds[index] && index < len(tosa.Rates) {
			return value * tosa.Rates[index]
		}
	}
	return value
}

// OutreachSummaryEngine runs the outreach summary steps in order and keeps a trace of each.
type OutreachSummaryEngine struct {
	Steps   []OutreachSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachSummaryEngine) Price(item *OutreachSummary) float64 {
	current := item.ProjectedValue()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachSummaryEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachSummaryEngine) EvaluateAll(items []*OutreachSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachSummaryEngine() *OutreachSummaryEngine {
	return &OutreachSummaryEngine{
		Steps: []OutreachSummaryStep{
			&RegionOutreachSummaryAdjuster{Factors: map[string]float64{"online": 1.15}},
			&MinimumOutreachSummaryAdjuster{Minimum: 3.3},
			&OutreachSummaryMinimumOffsetAdjuster{Weight: 0.73},
			&TieredOutreachSummaryAdjuster{Bounds: []float64{3525.0, 8736.0}, Rates: []float64{1.08, 0.98}},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 64024.9,
	}
}

// OutreachSummaryView how screens and exports show a outreach summary.
type OutreachSummaryView struct {
	Code        string
	Title       string
	Active      string
	Visible     string
	PackSize    string
	Minimum     string
	RegionText  string
	ExpiresAt   string
	Capacity    string
	CostText    string
	Ratio       string
	StatusLabel string
}

func ToOutreachSummaryView(item *OutreachSummary) *OutreachSummaryView {
	return &OutreachSummaryView{
		Code:        item.Code,
		Title:       item.Title,
		Active:      fmt.Sprintf("%v", item.Active),
		Visible:     fmt.Sprintf("%v", item.Visible),
		PackSize:    strconv.Itoa(item.PackSize),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		RegionText:  text.Truncate(item.Region, 120),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Capacity:    strconv.Itoa(item.Capacity),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachSummaryViews(items []*OutreachSummary) []*OutreachSummaryView {
	views := []*OutreachSummaryView{}
	for _, item := range items {
		views = append(views, ToOutreachSummaryView(item))
	}
	return views
}

func SumOutreachSummaryView(view *OutreachSummaryView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedPackSize) + parsedMinimum + float64(parsedExpiresAt), nil
}

// OutreachSummaryReport totals of outreach summaries by region.
type OutreachSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachSummaryReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachSummaryReport(title string, items []*OutreachSummary, clockValue clock.Clock) *OutreachSummaryReport {
	groups := collections.GroupBy(items, func(entry *OutreachSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachSummary) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeOutreachSummary runs the default retry policy against a probe that succeeds late.
func ProbeOutreachSummary() int {
	policy := retry.DefaultPolicy("outreach-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// OutreachSummaryBudgetFit counts how many amounts fit in a budget of 12947.0, in order.
func OutreachSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12947.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOutreachSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OutreachSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
