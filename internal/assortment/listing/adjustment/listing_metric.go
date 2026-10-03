package adjustment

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

// ListingMetricStatus where a listing metric is in its life cycle.
type ListingMetricStatus string

const (
	ListingMetricStatusProposed  ListingMetricStatus = "proposed"
	ListingMetricStatusApproved  ListingMetricStatus = "approved"
	ListingMetricStatusRejected  ListingMetricStatus = "rejected"
	ListingMetricStatusWithdrawn ListingMetricStatus = "withdrawn"
)

// ListingMetric is a listing metric as the listing team keeps it.
type ListingMetric struct {
	Code        string
	Label       string
	Margin      float64
	ExpiresAt   int
	Active      bool
	Country     string
	Tags        []string
	ExternalRef string
	Name        string
	Brand       string
	Status      ListingMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingMetric) IsTerminal() bool {
	switch l.Status {
	case ListingMetricStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingMetric) CanMoveTo(next ListingMetricStatus) bool {
	switch l.Status {
	case ListingMetricStatusProposed:
		switch next {
		case ListingMetricStatusRejected:
			return true
		}
		return false
	case ListingMetricStatusApproved:
		return next == ListingMetricStatusRejected || next == ListingMetricStatusWithdrawn
	case ListingMetricStatusRejected:
		switch next {
		case ListingMetricStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingMetric) MoveTo(next ListingMetricStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing metric %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *ListingMetric) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *ListingMetric) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *ListingMetric) ProjectedLoad() float64 {
	return math.Round((l.Margin-float64(l.ExpiresAt))*100) / 100
}

func (l *ListingMetric) Copy() *ListingMetric {
	return &ListingMetric{
		Code:        l.Code,
		Label:       l.Label,
		Margin:      l.Margin,
		ExpiresAt:   l.ExpiresAt,
		Active:      l.Active,
		Country:     l.Country,
		Tags:        l.Tags,
		ExternalRef: l.ExternalRef,
		Name:        l.Name,
		Brand:       l.Brand,
		Status:      l.Status,
	}
}

func (l *ListingMetric) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewListingMetric starts a listing metric in status proposed.
func NewListingMetric(code string, label string) *ListingMetric {
	return &ListingMetric{
		Code:        code,
		Label:       label,
		Margin:      0.0,
		ExpiresAt:   0,
		Active:      false,
		Country:     "",
		Tags:        []string{},
		ExternalRef: "",
		Name:        "",
		Brand:       "",
		Status:      ListingMetricStatusProposed,
	}
}

// ListingMetricRule is a rule a listing metric must pass. Check returns its problems, or none.
type ListingMetricRule interface {
	Check(item *ListingMetric) []string
}

type ListingMetricCodeLengthRule struct {
	MaxLength int
}

var _ ListingMetricRule = (*ListingMetricCodeLengthRule)(nil)

func (l *ListingMetricCodeLengthRule) Check(item *ListingMetric) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingMetricTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ListingMetricRule = (*ListingMetricTagsLimitRule)(nil)

func (l *ListingMetricTagsLimitRule) Check(item *ListingMetric) []string {
	problems := []string{}
	if len(item.Tags) > l.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), l.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(l.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ListingMetricLabelLengthRule struct {
	MaxLength int
}

var _ ListingMetricRule = (*ListingMetricLabelLengthRule)(nil)

func (l *ListingMetricLabelLengthRule) Check(item *ListingMetric) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingMetricCodePrefixRule struct {
	Prefix string
}

var _ ListingMetricRule = (*ListingMetricCodePrefixRule)(nil)

func (l *ListingMetricCodePrefixRule) Check(item *ListingMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingMetricActiveGuardRule struct {
	Limit float64
}

var _ ListingMetricRule = (*ListingMetricActiveGuardRule)(nil)

func (l *ListingMetricActiveGuardRule) Check(item *ListingMetric) []string {
	if item.Active && item.Margin > l.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while active", item.Margin, l.Limit)}
	}
	return []string{}
}

type ListingMetricRequiredCodeRule struct {
	Message string
}

var _ ListingMetricRule = (*ListingMetricRequiredCodeRule)(nil)

func (l *ListingMetricRequiredCodeRule) Check(item *ListingMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingMetricValidator runs every rule of a listing metric.
type ListingMetricValidator struct {
	Rules []ListingMetricRule
}

func (l *ListingMetricValidator) Validate(item *ListingMetric) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingMetricValidator) RequireValid(item *ListingMetric) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingMetricValidator) ValidateAll(items []*ListingMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingMetricValidator() *ListingMetricValidator {
	return &ListingMetricValidator{
		Rules: []ListingMetricRule{
			&ListingMetricCodeLengthRule{MaxLength: 86400},
			&ListingMetricTagsLimitRule{MaxCount: 80, Banned: []string{"legacy", "rolling"}},
			&ListingMetricLabelLengthRule{MaxLength: 3600},
			&ListingMetricCodePrefixRule{Prefix: "Q"},
			&ListingMetricActiveGuardRule{Limit: 5.4},
			&ListingMetricRequiredCodeRule{Message: "listing metric needs an entry"},
		},
	}
}

// ListingMetricAdjuster is one step of the listing metric calculation.
type ListingMetricAdjuster interface {
	Describe() string
	Adjust(item *ListingMetric, value float64) float64
}

type CapListingMetricAdjuster struct {
	Cap float64
}

var _ ListingMetricAdjuster = (*CapListingMetricAdjuster)(nil)

func (c *CapListingMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingMetricAdjuster) Adjust(item *ListingMetric, value float64) float64 {
	return min(value, c.Cap)
}

type ListingMetricExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ ListingMetricAdjuster = (*ListingMetricExpiresAtOffsetAdjuster)(nil)

func (l *ListingMetricExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", l.Weight)
}

func (l *ListingMetricExpiresAtOffsetAdjuster) Adjust(item *ListingMetric, value float64) float64 {
	return value + float64(item.ExpiresAt)*l.Weight
}

type PercentListingMetricAdjuster struct {
	Percent float64
}

var _ ListingMetricAdjuster = (*PercentListingMetricAdjuster)(nil)

func (p *PercentListingMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingMetricAdjuster) Adjust(item *ListingMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingListingMetricAdjuster struct {
	Step float64
}

var _ ListingMetricAdjuster = (*RoundingListingMetricAdjuster)(nil)

func (r *RoundingListingMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingMetricAdjuster) Adjust(item *ListingMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredListingMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingMetricAdjuster = (*TieredListingMetricAdjuster)(nil)

func (tlma *TieredListingMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlma.Bounds))
}

func (tlma *TieredListingMetricAdjuster) Adjust(item *ListingMetric, value float64) float64 {
	for index := range len(tlma.Bounds) {
		if value <= tlma.Bounds[index] && index < len(tlma.Rates) {
			return value * tlma.Rates[index]
		}
	}
	return value
}

type FlaggedListingMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingMetricAdjuster = (*FlaggedListingMetricAdjuster)(nil)

func (f *FlaggedListingMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingMetricAdjuster) Adjust(item *ListingMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ListingMetricEngine runs the listing metric steps in order and keeps a trace of each.
type ListingMetricEngine struct {
	Steps   []ListingMetricAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingMetricEngine) Evaluate(item *ListingMetric) float64 {
	current := item.ProjectedLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingMetricEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingMetricEngine) EvaluateAll(items []*ListingMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingMetricEngine(flagsValue *flags.Registry) *ListingMetricEngine {
	return &ListingMetricEngine{
		Steps: []ListingMetricAdjuster{
			&CapListingMetricAdjuster{Cap: 20555.0},
			&ListingMetricExpiresAtOffsetAdjuster{Weight: 0.21},
			&PercentListingMetricAdjuster{Percent: 4.3},
			&RoundingListingMetricAdjuster{Step: 0.05},
			&TieredListingMetricAdjuster{
				Bounds: []float64{274.0, 1919.0, 2165.0, 2308.0},
				Rates:  []float64{1.16, 1.06, 0.85, 0.88},
			},
			&FlaggedListingMetricAdjuster{Flags: flagsValue, Flag: "listing-metric-pending", Percent: 9.9},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 50302.0,
	}
}

// ListingMetricView how screens and exports show a listing metric.
type ListingMetricView struct {
	Code        string
	Label       string
	MarginText  string
	ExpiresAt   string
	Active      string
	Country     string
	ExternalRef string
	Name        string
	Brand       string
	StatusLabel string
}

func ToListingMetricView(item *ListingMetric) *ListingMetricView {
	return &ListingMetricView{
		Code:        text.Truncate(item.Code, 80),
		Label:       item.Label,
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Active:      fmt.Sprintf("%v", item.Active),
		Country:     item.Country,
		ExternalRef: item.ExternalRef,
		Name:        item.Name,
		Brand:       item.Brand,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingMetricViews(items []*ListingMetric) []*ListingMetricView {
	views := []*ListingMetricView{}
	for _, item := range items {
		views = append(views, ToListingMetricView(item))
	}
	return views
}

func SumListingMetricView(view *ListingMetricView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedMargin + float64(parsedExpiresAt), nil
}

// ListingMetricReport totals of listing metrics by country.
type ListingMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingMetricReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingMetricReport(title string, items []*ListingMetric, clockValue clock.Clock) *ListingMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &ListingMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ListingMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyListingMetric names the band a listing metric score falls in.
func ClassifyListingMetric(score float64) string {
	if score < 3.0 {
		return "elevated"
	}
	if score < 4.6 {
		return "minimal"
	}
	return "ok"
}

func ListingMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeListingMetric runs the default retry policy against a probe that succeeds late.
func ProbeListingMetric() int {
	policy := retry.DefaultPolicy("listing-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
