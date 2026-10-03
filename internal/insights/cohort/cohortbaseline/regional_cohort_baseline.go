// Package cohortbaseline holds the regional cohort baseline records of insights's cohort work, and the rules,
// stores, and calculations around them.
package cohortbaseline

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

// RegionalCohortBaselineStatus where a regional cohort baseline is in its life cycle.
type RegionalCohortBaselineStatus string

const (
	RegionalCohortBaselineStatusDraft     RegionalCohortBaselineStatus = "draft"
	RegionalCohortBaselineStatusPending   RegionalCohortBaselineStatus = "pending"
	RegionalCohortBaselineStatusActive    RegionalCohortBaselineStatus = "active"
	RegionalCohortBaselineStatusSuspended RegionalCohortBaselineStatus = "suspended"
	RegionalCohortBaselineStatusClosed    RegionalCohortBaselineStatus = "closed"
)

// RegionalCohortBaseline is a regional cohort baseline as the cohort team keeps it.
type RegionalCohortBaseline struct {
	Code      string
	Title     string
	Region    string
	Maximum   float64
	GraceDays int
	Status    RegionalCohortBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCohortBaseline) IsTerminal() bool {
	switch r.Status {
	case RegionalCohortBaselineStatusClosed:
		return true
	}
	return false
}

func (r *RegionalCohortBaseline) CanMoveTo(next RegionalCohortBaselineStatus) bool {
	switch r.Status {
	case RegionalCohortBaselineStatusDraft:
		return next == RegionalCohortBaselineStatusActive
	case RegionalCohortBaselineStatusPending:
		switch next {
		case RegionalCohortBaselineStatusActive:
			return true
		}
		return false
	case RegionalCohortBaselineStatusActive:
		return next == RegionalCohortBaselineStatusClosed
	case RegionalCohortBaselineStatusSuspended:
		return next == RegionalCohortBaselineStatusClosed
	}
	return false
}

func (r *RegionalCohortBaseline) MoveTo(next RegionalCohortBaselineStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional cohort baseline %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCohortBaseline) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RegionalCohortBaseline) ProjectedExposure() float64 {
	return math.Round((float64(r.GraceDays)-r.Maximum)*100) / 100
}

func (r *RegionalCohortBaseline) Copy() *RegionalCohortBaseline {
	return &RegionalCohortBaseline{
		Code:      r.Code,
		Title:     r.Title,
		Region:    r.Region,
		Maximum:   r.Maximum,
		GraceDays: r.GraceDays,
		Status:    r.Status,
	}
}

func (r *RegionalCohortBaseline) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRegionalCohortBaseline starts a regional cohort baseline in status draft.
func NewRegionalCohortBaseline(code string, title string) *RegionalCohortBaseline {
	return &RegionalCohortBaseline{
		Code:      code,
		Title:     title,
		Region:    "",
		Maximum:   0.0,
		GraceDays: 0,
		Status:    RegionalCohortBaselineStatusDraft,
	}
}

// RegionalCohortBaselineRule is a rule a regional cohort baseline must pass. Check returns its problems, or
// none.
type RegionalCohortBaselineRule interface {
	Check(item *RegionalCohortBaseline) []string
}

type RegionalCohortBaselineRequiredRegionRule struct {
	Message string
}

var _ RegionalCohortBaselineRule = (*RegionalCohortBaselineRequiredRegionRule)(nil)

func (r *RegionalCohortBaselineRequiredRegionRule) Check(item *RegionalCohortBaseline) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCohortBaselineCodeLengthRule struct {
	MaxLength int
}

var _ RegionalCohortBaselineRule = (*RegionalCohortBaselineCodeLengthRule)(nil)

func (r *RegionalCohortBaselineCodeLengthRule) Check(item *RegionalCohortBaseline) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCohortBaselineAllowedRegionRule struct {
	Allowed []string
}

var _ RegionalCohortBaselineRule = (*RegionalCohortBaselineAllowedRegionRule)(nil)

func (r *RegionalCohortBaselineAllowedRegionRule) Check(item *RegionalCohortBaseline) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is above maximum", item.Region)}
	}
	return []string{}
}

type RegionalCohortBaselineRequiredTitleRule struct {
	Message string
}

var _ RegionalCohortBaselineRule = (*RegionalCohortBaselineRequiredTitleRule)(nil)

func (r *RegionalCohortBaselineRequiredTitleRule) Check(item *RegionalCohortBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCohortBaselineTitleLengthRule struct {
	MaxLength int
}

var _ RegionalCohortBaselineRule = (*RegionalCohortBaselineTitleLengthRule)(nil)

func (r *RegionalCohortBaselineTitleLengthRule) Check(item *RegionalCohortBaseline) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalCohortBaselineValidator runs every rule of a regional cohort baseline.
type RegionalCohortBaselineValidator struct {
	Rules []RegionalCohortBaselineRule
}

func (r *RegionalCohortBaselineValidator) Validate(item *RegionalCohortBaseline) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalCohortBaselineValidator) RequireValid(item *RegionalCohortBaseline) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCohortBaselineValidator) ValidateAll(items []*RegionalCohortBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCohortBaselineValidator() *RegionalCohortBaselineValidator {
	return &RegionalCohortBaselineValidator{
		Rules: []RegionalCohortBaselineRule{
			&RegionalCohortBaselineRequiredRegionRule{Message: "regional cohort baseline needs an entry"},
			&RegionalCohortBaselineCodeLengthRule{MaxLength: 80},
			&RegionalCohortBaselineAllowedRegionRule{Allowed: []string{}},
			&RegionalCohortBaselineRequiredTitleRule{Message: "regional cohort baseline needs a value"},
			&RegionalCohortBaselineTitleLengthRule{MaxLength: 3600},
		},
	}
}

// RegionalCohortBaselineModifier is one step of the regional cohort baseline calculation.
type RegionalCohortBaselineModifier interface {
	Describe() string
	Adjust(item *RegionalCohortBaseline, value float64) float64
}

type CapRegionalCohortBaselineAdjuster struct {
	Cap float64
}

var _ RegionalCohortBaselineModifier = (*CapRegionalCohortBaselineAdjuster)(nil)

func (c *CapRegionalCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCohortBaselineAdjuster) Adjust(item *RegionalCohortBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRegionalCohortBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalCohortBaselineModifier = (*FlaggedRegionalCohortBaselineAdjuster)(nil)

func (f *FlaggedRegionalCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalCohortBaselineAdjuster) Adjust(item *RegionalCohortBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumRegionalCohortBaselineAdjuster struct {
	Minimum float64
}

var _ RegionalCohortBaselineModifier = (*MinimumRegionalCohortBaselineAdjuster)(nil)

func (m *MinimumRegionalCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalCohortBaselineAdjuster) Adjust(item *RegionalCohortBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRegionalCohortBaselineAdjuster struct {
	Percent float64
}

var _ RegionalCohortBaselineModifier = (*PercentRegionalCohortBaselineAdjuster)(nil)

func (p *PercentRegionalCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCohortBaselineAdjuster) Adjust(item *RegionalCohortBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionalCohortBaselineMaximumOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCohortBaselineModifier = (*RegionalCohortBaselineMaximumOffsetAdjuster)(nil)

func (r *RegionalCohortBaselineMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", r.Weight)
}

func (r *RegionalCohortBaselineMaximumOffsetAdjuster) Adjust(item *RegionalCohortBaseline, value float64) float64 {
	return value + item.Maximum*r.Weight
}

type TieredRegionalCohortBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalCohortBaselineModifier = (*TieredRegionalCohortBaselineAdjuster)(nil)

func (trcba *TieredRegionalCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcba.Bounds))
}

func (trcba *TieredRegionalCohortBaselineAdjuster) Adjust(item *RegionalCohortBaseline, value float64) float64 {
	for index := range len(trcba.Bounds) {
		if value <= trcba.Bounds[index] && index < len(trcba.Rates) {
			return value * trcba.Rates[index]
		}
	}
	return value
}

// RegionalCohortBaselineEngine runs the regional cohort baseline steps in order and keeps a trace of each.
type RegionalCohortBaselineEngine struct {
	Steps   []RegionalCohortBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCohortBaselineEngine) Evaluate(item *RegionalCohortBaseline) float64 {
	current := item.ProjectedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalCohortBaselineEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCohortBaselineEngine) EvaluateAll(items []*RegionalCohortBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRegionalCohortBaselineEngine(flagsValue *flags.Registry) *RegionalCohortBaselineEngine {
	return &RegionalCohortBaselineEngine{
		Steps: []RegionalCohortBaselineModifier{
			&CapRegionalCohortBaselineAdjuster{Cap: 6019.0},
			&FlaggedRegionalCohortBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-cohort-baseline-fallback",
				Percent: -9.8,
			},
			&MinimumRegionalCohortBaselineAdjuster{Minimum: 4.5},
			&PercentRegionalCohortBaselineAdjuster{Percent: -12.0},
			&RegionalCohortBaselineMaximumOffsetAdjuster{Weight: 0.45},
			&TieredRegionalCohortBaselineAdjuster{
				Bounds: []float64{3889.0, 4094.0, 9679.0},
				Rates:  []float64{0.86, 1.17, 1.17},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 78385.0,
	}
}

// RegionalCohortBaselineView how screens and exports show a regional cohort baseline.
type RegionalCohortBaselineView struct {
	CodeText    string
	Title       string
	Region      string
	MaximumText string
	GraceDays   string
	StatusLabel string
}

func ToRegionalCohortBaselineView(item *RegionalCohortBaseline) *RegionalCohortBaselineView {
	return &RegionalCohortBaselineView{
		CodeText:    text.Truncate(item.Code, 120),
		Title:       item.Title,
		Region:      item.Region,
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalCohortBaselineViews(items []*RegionalCohortBaseline) []*RegionalCohortBaselineView {
	views := []*RegionalCohortBaselineView{}
	for _, item := range items {
		views = append(views, ToRegionalCohortBaselineView(item))
	}
	return views
}

func SumRegionalCohortBaselineView(view *RegionalCohortBaselineView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMaximum + float64(parsedGraceDays), nil
}

// RegionalCohortBaselineReport totals of regional cohort baselines by region.
type RegionalCohortBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCohortBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCohortBaselineReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalCohortBaselineReport(title string, items []*RegionalCohortBaseline, clockValue clock.Clock) *RegionalCohortBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &RegionalCohortBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalCohortBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// RegionalCohortBaselineBudgetFit counts how many amounts fit in a budget of 71476.0, in order.
func RegionalCohortBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71476.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalCohortBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
