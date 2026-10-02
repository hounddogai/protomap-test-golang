// Package metric holds the default seller tier metric records of marketplace's seller tier work, and the
// rules, stores, and calculations around them.
package metric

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultSellerTierMetricStatus where a default seller tier metric is in its life cycle.
type DefaultSellerTierMetricStatus string

const (
	DefaultSellerTierMetricStatusOpen     DefaultSellerTierMetricStatus = "open"
	DefaultSellerTierMetricStatusInReview DefaultSellerTierMetricStatus = "in_review"
	DefaultSellerTierMetricStatusResolved DefaultSellerTierMetricStatus = "resolved"
	DefaultSellerTierMetricStatusReopened DefaultSellerTierMetricStatus = "reopened"
	DefaultSellerTierMetricStatusArchived DefaultSellerTierMetricStatus = "archived"
)

// DefaultSellerTierMetric is a default seller tier metric. Its code is unique within a tenant.
type DefaultSellerTierMetric struct {
	Code         string
	Title        string
	Archived     bool
	WindowDays   int
	ReorderPoint int
	Status       DefaultSellerTierMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultSellerTierMetric) IsTerminal() bool {
	switch d.Status {
	case DefaultSellerTierMetricStatusArchived:
		return true
	}
	return false
}

func (d *DefaultSellerTierMetric) CanMoveTo(next DefaultSellerTierMetricStatus) bool {
	switch d.Status {
	case DefaultSellerTierMetricStatusOpen:
		return next == DefaultSellerTierMetricStatusResolved || next == DefaultSellerTierMetricStatusReopened
	case DefaultSellerTierMetricStatusInReview:
		switch next {
		case DefaultSellerTierMetricStatusResolved:
			return true
		}
		return false
	case DefaultSellerTierMetricStatusResolved:
		return next == DefaultSellerTierMetricStatusReopened
	case DefaultSellerTierMetricStatusReopened:
		return next == DefaultSellerTierMetricStatusArchived
	}
	return false
}

func (d *DefaultSellerTierMetric) MoveTo(next DefaultSellerTierMetricStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default seller tier metric %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultSellerTierMetric) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DefaultSellerTierMetric) AdjustedValue() float64 {
	return math.Round((float64(d.ReorderPoint)-float64(d.WindowDays))*100) / 100
}

func (d *DefaultSellerTierMetric) Copy() *DefaultSellerTierMetric {
	return &DefaultSellerTierMetric{
		Code:         d.Code,
		Title:        d.Title,
		Archived:     d.Archived,
		WindowDays:   d.WindowDays,
		ReorderPoint: d.ReorderPoint,
		Status:       d.Status,
	}
}

func (d *DefaultSellerTierMetric) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultSellerTierMetric starts a default seller tier metric in status open.
func NewDefaultSellerTierMetric(code string, title string) *DefaultSellerTierMetric {
	return &DefaultSellerTierMetric{
		Code:         code,
		Title:        title,
		Archived:     false,
		WindowDays:   0,
		ReorderPoint: 0,
		Status:       DefaultSellerTierMetricStatusOpen,
	}
}

// DefaultSellerTierMetricRule is a rule a default seller tier metric must pass. Check returns its problems,
// or none.
type DefaultSellerTierMetricRule interface {
	Check(item *DefaultSellerTierMetric) []string
}

type DefaultSellerTierMetricReorderPointRangeRule struct {
	Min int
	Max int
}

var _ DefaultSellerTierMetricRule = (*DefaultSellerTierMetricReorderPointRangeRule)(nil)

func (d *DefaultSellerTierMetricReorderPointRangeRule) Check(item *DefaultSellerTierMetric) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultSellerTierMetricWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ DefaultSellerTierMetricRule = (*DefaultSellerTierMetricWindowDaysRangeRule)(nil)

func (d *DefaultSellerTierMetricWindowDaysRangeRule) Check(item *DefaultSellerTierMetric) []string {
	value := item.WindowDays
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultSellerTierMetricCodePrefixRule struct {
	Prefix string
}

var _ DefaultSellerTierMetricRule = (*DefaultSellerTierMetricCodePrefixRule)(nil)

func (d *DefaultSellerTierMetricCodePrefixRule) Check(item *DefaultSellerTierMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultSellerTierMetricCodeLengthRule struct {
	MaxLength int
}

var _ DefaultSellerTierMetricRule = (*DefaultSellerTierMetricCodeLengthRule)(nil)

func (d *DefaultSellerTierMetricCodeLengthRule) Check(item *DefaultSellerTierMetric) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultSellerTierMetricRequiredTitleRule struct {
	Message string
}

var _ DefaultSellerTierMetricRule = (*DefaultSellerTierMetricRequiredTitleRule)(nil)

func (d *DefaultSellerTierMetricRequiredTitleRule) Check(item *DefaultSellerTierMetric) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultSellerTierMetricRequiredCodeRule struct {
	Message string
}

var _ DefaultSellerTierMetricRule = (*DefaultSellerTierMetricRequiredCodeRule)(nil)

func (d *DefaultSellerTierMetricRequiredCodeRule) Check(item *DefaultSellerTierMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultSellerTierMetricValidator runs every rule of a default seller tier metric.
type DefaultSellerTierMetricValidator struct {
	Rules []DefaultSellerTierMetricRule
}

func (d *DefaultSellerTierMetricValidator) Validate(item *DefaultSellerTierMetric) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultSellerTierMetricValidator) RequireValid(item *DefaultSellerTierMetric) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultSellerTierMetricValidator) ValidateAll(items []*DefaultSellerTierMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultSellerTierMetricValidator() *DefaultSellerTierMetricValidator {
	return &DefaultSellerTierMetricValidator{
		Rules: []DefaultSellerTierMetricRule{
			&DefaultSellerTierMetricReorderPointRangeRule{Min: 80, Max: 86400},
			&DefaultSellerTierMetricWindowDaysRangeRule{Min: 255, Max: 1000},
			&DefaultSellerTierMetricCodePrefixRule{Prefix: "X"},
			&DefaultSellerTierMetricCodeLengthRule{MaxLength: 255},
			&DefaultSellerTierMetricRequiredTitleRule{Message: "default seller tier metric needs this field"},
			&DefaultSellerTierMetricRequiredCodeRule{Message: "default seller tier metric needs a value"},
		},
	}
}

// DefaultSellerTierMetricView how screens and exports show a default seller tier metric.
type DefaultSellerTierMetricView struct {
	Code         string
	TitleText    string
	Archived     string
	WindowDays   string
	ReorderPoint string
	StatusLabel  string
}

func ToDefaultSellerTierMetricView(item *DefaultSellerTierMetric) *DefaultSellerTierMetricView {
	return &DefaultSellerTierMetricView{
		Code:         item.Code,
		TitleText:    item.Title,
		Archived:     fmt.Sprintf("%v", item.Archived),
		WindowDays:   strconv.Itoa(item.WindowDays),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultSellerTierMetricViews(items []*DefaultSellerTierMetric) []*DefaultSellerTierMetricView {
	views := []*DefaultSellerTierMetricView{}
	for _, item := range items {
		views = append(views, ToDefaultSellerTierMetricView(item))
	}
	return views
}

func SumDefaultSellerTierMetricView(view *DefaultSellerTierMetricView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedReorderPoint), nil
}

// DefaultSellerTierMetricReport totals of default seller tier metrics by title.
type DefaultSellerTierMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultSellerTierMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultSellerTierMetricReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultSellerTierMetricReport(title string, items []*DefaultSellerTierMetric, clockValue clock.Clock) *DefaultSellerTierMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &DefaultSellerTierMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeDefaultSellerTierMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultSellerTierMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func DefaultSellerTierMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbeDefaultSellerTierMetric runs the default retry policy against a probe that succeeds late.
func ProbeDefaultSellerTierMetric() int {
	policy := retry.DefaultPolicy("default-seller-tier-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
