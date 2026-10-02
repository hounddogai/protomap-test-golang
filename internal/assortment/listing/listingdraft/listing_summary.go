package listingdraft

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

// ListingSummaryStatus where a listing summary is in its life cycle.
type ListingSummaryStatus string

const (
	ListingSummaryStatusRequested ListingSummaryStatus = "requested"
	ListingSummaryStatusGranted   ListingSummaryStatus = "granted"
	ListingSummaryStatusRevoked   ListingSummaryStatus = "revoked"
	ListingSummaryStatusExpired   ListingSummaryStatus = "expired"
)

// ListingSummary is the record of a listing summary and its current status.
type ListingSummary struct {
	Code            string
	Title           string
	ExternalRef     string
	MarginRate      float64
	Discount        float64
	DurationMinutes int
	Status          ListingSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingSummary) IsTerminal() bool {
	switch l.Status {
	case ListingSummaryStatusExpired:
		return true
	}
	return false
}

func (l *ListingSummary) CanMoveTo(next ListingSummaryStatus) bool {
	switch l.Status {
	case ListingSummaryStatusRequested:
		return next == ListingSummaryStatusRevoked
	case ListingSummaryStatusGranted:
		return next == ListingSummaryStatusRevoked || next == ListingSummaryStatusExpired
	case ListingSummaryStatusRevoked:
		return next == ListingSummaryStatusExpired
	}
	return false
}

func (l *ListingSummary) MoveTo(next ListingSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingSummary) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *ListingSummary) EffectiveVolume() float64 {
	return math.Round(l.Discount*l.MarginRate*100) / 100
}

func (l *ListingSummary) Copy() *ListingSummary {
	return &ListingSummary{
		Code:            l.Code,
		Title:           l.Title,
		ExternalRef:     l.ExternalRef,
		MarginRate:      l.MarginRate,
		Discount:        l.Discount,
		DurationMinutes: l.DurationMinutes,
		Status:          l.Status,
	}
}

func (l *ListingSummary) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingSummary starts a listing summary in status requested.
func NewListingSummary(code string, title string) *ListingSummary {
	return &ListingSummary{
		Code:            code,
		Title:           title,
		ExternalRef:     "",
		MarginRate:      0.0,
		Discount:        0.0,
		DurationMinutes: 0,
		Status:          ListingSummaryStatusRequested,
	}
}

// ListingSummaryView how screens and exports show a listing summary.
type ListingSummaryView struct {
	Code                string
	Title               string
	ExternalRef         string
	MarginRateText      string
	Discount            string
	DurationMinutesText string
	StatusLabel         string
}

func ToListingSummaryView(item *ListingSummary) *ListingSummaryView {
	return &ListingSummaryView{
		Code:                text.Truncate(item.Code, 64),
		Title:               item.Title,
		ExternalRef:         text.Truncate(item.ExternalRef, 120),
		MarginRateText:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Discount:            strconv.FormatFloat(item.Discount, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToListingSummaryViews(items []*ListingSummary) []*ListingSummaryView {
	views := []*ListingSummaryView{}
	for _, item := range items {
		views = append(views, ToListingSummaryView(item))
	}
	return views
}

func SumListingSummaryView(view *ListingSummaryView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedMarginRate + parsedDiscount + float64(parsedDurationMinutes), nil
}

// ListingSummaryReport totals of listing summaries by title.
type ListingSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingSummaryReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildListingSummaryReport(title string, items []*ListingSummary, clockValue clock.Clock) *ListingSummaryReport {
	groups := collections.GroupBy(items, func(entry *ListingSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingSummary) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyListingSummary names the band a listing summary score falls in.
func ClassifyListingSummary(score float64) string {
	if score < 21.1 {
		return "low"
	}
	if score < 25.2 {
		return "minimal"
	}
	if score < 29.5 {
		return "ok"
	}
	return "critical"
}

// ProbeListingSummary runs the default retry policy against a probe that succeeds late.
func ProbeListingSummary() int {
	policy := retry.DefaultPolicy("listing-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ListingSummaryBudgetFit counts how many amounts fit in a budget of 86208.0, in order.
func ListingSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86208.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
