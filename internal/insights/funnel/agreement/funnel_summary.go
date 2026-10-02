package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelSummaryStatus where a funnel summary is in its life cycle.
type FunnelSummaryStatus string

const (
	FunnelSummaryStatusDraft     FunnelSummaryStatus = "draft"
	FunnelSummaryStatusPending   FunnelSummaryStatus = "pending"
	FunnelSummaryStatusActive    FunnelSummaryStatus = "active"
	FunnelSummaryStatusSuspended FunnelSummaryStatus = "suspended"
	FunnelSummaryStatusClosed    FunnelSummaryStatus = "closed"
)

// FunnelSummary is the record of a funnel summary and its current status.
type FunnelSummary struct {
	Code      string
	Title     string
	Summary   string
	Channel   string
	Active    bool
	StartsAt  int
	Ceiling   float64
	GraceDays int
	Source    string
	Status    FunnelSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelSummary) IsTerminal() bool {
	switch f.Status {
	case FunnelSummaryStatusClosed:
		return true
	}
	return false
}

func (f *FunnelSummary) CanMoveTo(next FunnelSummaryStatus) bool {
	switch f.Status {
	case FunnelSummaryStatusDraft:
		return next == FunnelSummaryStatusSuspended
	case FunnelSummaryStatusPending:
		return next == FunnelSummaryStatusActive || next == FunnelSummaryStatusSuspended
	case FunnelSummaryStatusActive:
		return next == FunnelSummaryStatusSuspended || next == FunnelSummaryStatusClosed
	case FunnelSummaryStatusSuspended:
		return next == FunnelSummaryStatusClosed
	}
	return false
}

func (f *FunnelSummary) MoveTo(next FunnelSummaryStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel summary %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelSummary) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FunnelSummary) ProjectedValue() float64 {
	return math.Round((f.Ceiling+float64(f.GraceDays))*100) / 100
}

func (f *FunnelSummary) Copy() *FunnelSummary {
	return &FunnelSummary{
		Code:      f.Code,
		Title:     f.Title,
		Summary:   f.Summary,
		Channel:   f.Channel,
		Active:    f.Active,
		StartsAt:  f.StartsAt,
		Ceiling:   f.Ceiling,
		GraceDays: f.GraceDays,
		Source:    f.Source,
		Status:    f.Status,
	}
}

func (f *FunnelSummary) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFunnelSummary starts a funnel summary in status draft.
func NewFunnelSummary(code string, title string) *FunnelSummary {
	return &FunnelSummary{
		Code:      code,
		Title:     title,
		Summary:   "",
		Channel:   "",
		Active:    false,
		StartsAt:  0,
		Ceiling:   0.0,
		GraceDays: 0,
		Source:    "",
		Status:    FunnelSummaryStatusDraft,
	}
}

// FunnelSummaryRule is a rule a funnel summary must pass. Check returns its problems, or none.
type FunnelSummaryRule interface {
	Check(item *FunnelSummary) []string
}

type FunnelSummaryRequiredTitleRule struct {
	Message string
}

var _ FunnelSummaryRule = (*FunnelSummaryRequiredTitleRule)(nil)

func (f *FunnelSummaryRequiredTitleRule) Check(item *FunnelSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelSummaryCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelSummaryRule = (*FunnelSummaryCeilingRangeRule)(nil)

func (f *FunnelSummaryCeilingRangeRule) Check(item *FunnelSummary) []string {
	value := item.Ceiling
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelSummaryCodePrefixRule struct {
	Prefix string
}

var _ FunnelSummaryRule = (*FunnelSummaryCodePrefixRule)(nil)

func (f *FunnelSummaryCodePrefixRule) Check(item *FunnelSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelSummaryTitleLengthRule struct {
	MaxLength int
}

var _ FunnelSummaryRule = (*FunnelSummaryTitleLengthRule)(nil)

func (f *FunnelSummaryTitleLengthRule) Check(item *FunnelSummary) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelSummaryValidator runs every rule of a funnel summary.
type FunnelSummaryValidator struct {
	Rules []FunnelSummaryRule
}

func (f *FunnelSummaryValidator) Validate(item *FunnelSummary) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelSummaryValidator) RequireValid(item *FunnelSummary) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelSummaryValidator) ValidateAll(items []*FunnelSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelSummaryValidator() *FunnelSummaryValidator {
	return &FunnelSummaryValidator{
		Rules: []FunnelSummaryRule{
			&FunnelSummaryRequiredTitleRule{Message: "funnel summary needs this field"},
			&FunnelSummaryCeilingRangeRule{Min: 9.3, Max: 2591.0},
			&FunnelSummaryCodePrefixRule{Prefix: "X"},
			&FunnelSummaryTitleLengthRule{MaxLength: 120},
		},
	}
}

// FunnelSummaryReport totals of funnel summaries by channel.
type FunnelSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelSummaryReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelSummaryReport(title string, items []*FunnelSummary, clockValue clock.Clock) *FunnelSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &FunnelSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyFunnelSummary names the band a funnel summary score falls in.
func ClassifyFunnelSummary(score float64) string {
	if score < 17.5 {
		return "ok"
	}
	if score < 25.2 {
		return "watch"
	}
	if score < 99.5 {
		return "medium"
	}
	return "critical"
}

func FunnelSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// NormalizeFunnelSummaryCode puts a funnel summary code in its canonical FS- form.
func NormalizeFunnelSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FunnelSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
