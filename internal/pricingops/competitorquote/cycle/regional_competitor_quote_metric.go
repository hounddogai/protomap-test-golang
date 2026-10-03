package cycle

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

// RegionalCompetitorQuoteMetricStatus where a regional competitor quote metric is in its life cycle.
type RegionalCompetitorQuoteMetricStatus string

const (
	RegionalCompetitorQuoteMetricStatusDraft     RegionalCompetitorQuoteMetricStatus = "draft"
	RegionalCompetitorQuoteMetricStatusPending   RegionalCompetitorQuoteMetricStatus = "pending"
	RegionalCompetitorQuoteMetricStatusActive    RegionalCompetitorQuoteMetricStatus = "active"
	RegionalCompetitorQuoteMetricStatusSuspended RegionalCompetitorQuoteMetricStatus = "suspended"
	RegionalCompetitorQuoteMetricStatusClosed    RegionalCompetitorQuoteMetricStatus = "closed"
)

// RegionalCompetitorQuoteMetric is a regional competitor quote metric. Its code is unique within a tenant.
type RegionalCompetitorQuoteMetric struct {
	Code        string
	Name        string
	Active      bool
	BatchSize   int
	Maximum     float64
	Approved    bool
	Description string
	Pinned      bool
	ExternalRef string
	UpdatedAt   int
	Status      RegionalCompetitorQuoteMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCompetitorQuoteMetric) IsTerminal() bool {
	switch r.Status {
	case RegionalCompetitorQuoteMetricStatusClosed:
		return true
	}
	return false
}

func (r *RegionalCompetitorQuoteMetric) CanMoveTo(next RegionalCompetitorQuoteMetricStatus) bool {
	switch r.Status {
	case RegionalCompetitorQuoteMetricStatusDraft:
		return next == RegionalCompetitorQuoteMetricStatusClosed
	case RegionalCompetitorQuoteMetricStatusPending:
		return next == RegionalCompetitorQuoteMetricStatusClosed
	case RegionalCompetitorQuoteMetricStatusActive:
		switch next {
		case RegionalCompetitorQuoteMetricStatusSuspended, RegionalCompetitorQuoteMetricStatusClosed:
			return true
		}
		return false
	case RegionalCompetitorQuoteMetricStatusSuspended:
		switch next {
		case RegionalCompetitorQuoteMetricStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCompetitorQuoteMetric) MoveTo(next RegionalCompetitorQuoteMetricStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional competitor quote metric %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalCompetitorQuoteMetric) Label() string {
	return fmt.Sprintf("%v %v", "regional competitor quote metric", r.Code)
}

func (r *RegionalCompetitorQuoteMetric) NetLoad() float64 {
	return math.Round(float64(r.UpdatedAt)*float64(r.BatchSize)*100) / 100
}

func (r *RegionalCompetitorQuoteMetric) Copy() *RegionalCompetitorQuoteMetric {
	return &RegionalCompetitorQuoteMetric{
		Code:        r.Code,
		Name:        r.Name,
		Active:      r.Active,
		BatchSize:   r.BatchSize,
		Maximum:     r.Maximum,
		Approved:    r.Approved,
		Description: r.Description,
		Pinned:      r.Pinned,
		ExternalRef: r.ExternalRef,
		UpdatedAt:   r.UpdatedAt,
		Status:      r.Status,
	}
}

func (r *RegionalCompetitorQuoteMetric) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalCompetitorQuoteMetric starts a regional competitor quote metric in status draft.
func NewRegionalCompetitorQuoteMetric(code string, name string) *RegionalCompetitorQuoteMetric {
	return &RegionalCompetitorQuoteMetric{
		Code:        code,
		Name:        name,
		Active:      false,
		BatchSize:   0,
		Maximum:     0.0,
		Approved:    false,
		Description: "",
		Pinned:      false,
		ExternalRef: "",
		UpdatedAt:   0,
		Status:      RegionalCompetitorQuoteMetricStatusDraft,
	}
}

// RegionalCompetitorQuoteMetricRule is a rule a regional competitor quote metric must pass. Check returns its
// problems, or none.
type RegionalCompetitorQuoteMetricRule interface {
	Check(item *RegionalCompetitorQuoteMetric) []string
}

type RegionalCompetitorQuoteMetricNameLengthRule struct {
	MaxLength int
}

var _ RegionalCompetitorQuoteMetricRule = (*RegionalCompetitorQuoteMetricNameLengthRule)(nil)

func (r *RegionalCompetitorQuoteMetricNameLengthRule) Check(item *RegionalCompetitorQuoteMetric) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCompetitorQuoteMetricExternalRefLengthRule struct {
	MaxLength int
}

var _ RegionalCompetitorQuoteMetricRule = (*RegionalCompetitorQuoteMetricExternalRefLengthRule)(nil)

func (r *RegionalCompetitorQuoteMetricExternalRefLengthRule) Check(item *RegionalCompetitorQuoteMetric) []string {
	size := len(item.ExternalRef)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCompetitorQuoteMetricMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalCompetitorQuoteMetricRule = (*RegionalCompetitorQuoteMetricMaximumRangeRule)(nil)

func (r *RegionalCompetitorQuoteMetricMaximumRangeRule) Check(item *RegionalCompetitorQuoteMetric) []string {
	value := item.Maximum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalCompetitorQuoteMetricValidator runs every rule of a regional competitor quote metric.
type RegionalCompetitorQuoteMetricValidator struct {
	Rules []RegionalCompetitorQuoteMetricRule
}

func (r *RegionalCompetitorQuoteMetricValidator) Validate(item *RegionalCompetitorQuoteMetric) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalCompetitorQuoteMetricValidator) RequireValid(item *RegionalCompetitorQuoteMetric) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCompetitorQuoteMetricValidator) ValidateAll(items []*RegionalCompetitorQuoteMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCompetitorQuoteMetricValidator() *RegionalCompetitorQuoteMetricValidator {
	return &RegionalCompetitorQuoteMetricValidator{
		Rules: []RegionalCompetitorQuoteMetricRule{
			&RegionalCompetitorQuoteMetricNameLengthRule{MaxLength: 120},
			&RegionalCompetitorQuoteMetricExternalRefLengthRule{MaxLength: 16},
			&RegionalCompetitorQuoteMetricMaximumRangeRule{Min: 4.2, Max: 4560.1},
		},
	}
}

// RegionalCompetitorQuoteMetricFactor is one step of the regional competitor quote metric calculation.
type RegionalCompetitorQuoteMetricFactor interface {
	Describe() string
	Adjust(item *RegionalCompetitorQuoteMetric, value float64) float64
}

type RoundingRegionalCompetitorQuoteMetricAdjuster struct {
	Step float64
}

var _ RegionalCompetitorQuoteMetricFactor = (*RoundingRegionalCompetitorQuoteMetricAdjuster)(nil)

func (r *RoundingRegionalCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalCompetitorQuoteMetricAdjuster) Adjust(item *RegionalCompetitorQuoteMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRegionalCompetitorQuoteMetricAdjuster struct {
	Percent float64
}

var _ RegionalCompetitorQuoteMetricFactor = (*PercentRegionalCompetitorQuoteMetricAdjuster)(nil)

func (p *PercentRegionalCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCompetitorQuoteMetricAdjuster) Adjust(item *RegionalCompetitorQuoteMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumRegionalCompetitorQuoteMetricAdjuster struct {
	Minimum float64
}

var _ RegionalCompetitorQuoteMetricFactor = (*MinimumRegionalCompetitorQuoteMetricAdjuster)(nil)

func (m *MinimumRegionalCompetitorQuoteMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalCompetitorQuoteMetricAdjuster) Adjust(item *RegionalCompetitorQuoteMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RegionalCompetitorQuoteMetricEngine runs the regional competitor quote metric steps in order and keeps a
// trace of each.
type RegionalCompetitorQuoteMetricEngine struct {
	Steps   []RegionalCompetitorQuoteMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCompetitorQuoteMetricEngine) Compute(item *RegionalCompetitorQuoteMetric) float64 {
	current := item.NetLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalCompetitorQuoteMetricEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCompetitorQuoteMetricEngine) EvaluateAll(items []*RegionalCompetitorQuoteMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalCompetitorQuoteMetricEngine() *RegionalCompetitorQuoteMetricEngine {
	return &RegionalCompetitorQuoteMetricEngine{
		Steps: []RegionalCompetitorQuoteMetricFactor{
			&RoundingRegionalCompetitorQuoteMetricAdjuster{Step: 0.1},
			&PercentRegionalCompetitorQuoteMetricAdjuster{Percent: -3.3},
			&MinimumRegionalCompetitorQuoteMetricAdjuster{Minimum: 5.5},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 36524.6,
	}
}

// RegionalCompetitorQuoteMetricView how screens and exports show a regional competitor quote metric.
type RegionalCompetitorQuoteMetricView struct {
	Code            string
	NameText        string
	ActiveText      string
	BatchSize       string
	Maximum         string
	Approved        string
	Description     string
	Pinned          string
	ExternalRefText string
	UpdatedAt       string
	StatusLabel     string
}

func ToRegionalCompetitorQuoteMetricView(item *RegionalCompetitorQuoteMetric) *RegionalCompetitorQuoteMetricView {
	return &RegionalCompetitorQuoteMetricView{
		Code:            item.Code,
		NameText:        item.Name,
		ActiveText:      fmt.Sprintf("%v", item.Active),
		BatchSize:       strconv.Itoa(item.BatchSize),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Approved:        fmt.Sprintf("%v", item.Approved),
		Description:     item.Description,
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		ExternalRefText: item.ExternalRef,
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalCompetitorQuoteMetricViews(items []*RegionalCompetitorQuoteMetric) []*RegionalCompetitorQuoteMetricView {
	views := []*RegionalCompetitorQuoteMetricView{}
	for _, item := range items {
		views = append(views, ToRegionalCompetitorQuoteMetricView(item))
	}
	return views
}

func SumRegionalCompetitorQuoteMetricView(view *RegionalCompetitorQuoteMetricView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedBatchSize) + parsedMaximum + float64(parsedUpdatedAt), nil
}

// RegionalCompetitorQuoteMetricReport totals of regional competitor quote metrics by name.
type RegionalCompetitorQuoteMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCompetitorQuoteMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCompetitorQuoteMetricReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRegionalCompetitorQuoteMetricReport(title string, items []*RegionalCompetitorQuoteMetric, clockValue clock.Clock) *RegionalCompetitorQuoteMetricReport {
	groups := collections.GroupBy(items, func(entry *RegionalCompetitorQuoteMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalCompetitorQuoteMetric) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalCompetitorQuoteMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRegionalCompetitorQuoteMetricCode puts a regional competitor quote metric code in its canonical
// RCQM- form.
func NormalizeRegionalCompetitorQuoteMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCQM-") {
		return clean
	}
	return fmt.Sprintf("RCQM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRegionalCompetitorQuoteMetric runs the default retry policy against a probe that succeeds late.
func ProbeRegionalCompetitorQuoteMetric() int {
	policy := retry.DefaultPolicy("regional-competitor-quote-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RegionalCompetitorQuoteMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeRegionalCompetitorQuoteMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
