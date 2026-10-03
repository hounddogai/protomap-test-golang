package milestone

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

// LenientRebateRecordStatus where a lenient rebate record is in its life cycle.
type LenientRebateRecordStatus string

const (
	LenientRebateRecordStatusPlanned    LenientRebateRecordStatus = "planned"
	LenientRebateRecordStatusScheduled  LenientRebateRecordStatus = "scheduled"
	LenientRebateRecordStatusInProgress LenientRebateRecordStatus = "in_progress"
	LenientRebateRecordStatusCompleted  LenientRebateRecordStatus = "completed"
	LenientRebateRecordStatusCancelled  LenientRebateRecordStatus = "cancelled"
)

// LenientRebateRecord is one lenient rebate record, with what the planners need to act on it.
type LenientRebateRecord struct {
	Code      string
	Name      string
	Limit     int
	UnitPrice float64
	Currency  string
	Approved  bool
	Status    LenientRebateRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientRebateRecord) IsTerminal() bool {
	switch l.Status {
	case LenientRebateRecordStatusCancelled:
		return true
	}
	return false
}

func (l *LenientRebateRecord) CanMoveTo(next LenientRebateRecordStatus) bool {
	switch l.Status {
	case LenientRebateRecordStatusPlanned:
		switch next {
		case LenientRebateRecordStatusCompleted:
			return true
		}
		return false
	case LenientRebateRecordStatusScheduled:
		return next == LenientRebateRecordStatusInProgress || next == LenientRebateRecordStatusCancelled
	case LenientRebateRecordStatusInProgress:
		switch next {
		case LenientRebateRecordStatusCompleted, LenientRebateRecordStatusCancelled:
			return true
		}
		return false
	case LenientRebateRecordStatusCompleted:
		return next == LenientRebateRecordStatusCancelled
	}
	return false
}

func (l *LenientRebateRecord) MoveTo(next LenientRebateRecordStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient rebate record %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientRebateRecord) Label() string {
	return fmt.Sprintf("%v %v", "lenient rebate record", l.Code)
}

func (l *LenientRebateRecord) NetLoad() float64 {
	return math.Round((float64(l.Limit)+l.UnitPrice)*100) / 100
}

func (l *LenientRebateRecord) Copy() *LenientRebateRecord {
	return &LenientRebateRecord{
		Code:      l.Code,
		Name:      l.Name,
		Limit:     l.Limit,
		UnitPrice: l.UnitPrice,
		Currency:  l.Currency,
		Approved:  l.Approved,
		Status:    l.Status,
	}
}

func (l *LenientRebateRecord) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientRebateRecord starts a lenient rebate record in status planned.
func NewLenientRebateRecord(code string, name string) *LenientRebateRecord {
	return &LenientRebateRecord{
		Code:      code,
		Name:      name,
		Limit:     0,
		UnitPrice: 0.0,
		Currency:  "",
		Approved:  false,
		Status:    LenientRebateRecordStatusPlanned,
	}
}

// LenientRebateRecordView how screens and exports show a lenient rebate record.
type LenientRebateRecordView struct {
	CodeText    string
	NameText    string
	Limit       string
	UnitPrice   string
	Currency    string
	Approved    string
	StatusLabel string
}

func ToLenientRebateRecordView(item *LenientRebateRecord) *LenientRebateRecordView {
	return &LenientRebateRecordView{
		CodeText:    item.Code,
		NameText:    item.Name,
		Limit:       strconv.Itoa(item.Limit),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Currency:    text.Truncate(item.Currency, 120),
		Approved:    fmt.Sprintf("%v", item.Approved),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientRebateRecordViews(items []*LenientRebateRecord) []*LenientRebateRecordView {
	views := []*LenientRebateRecordView{}
	for _, item := range items {
		views = append(views, ToLenientRebateRecordView(item))
	}
	return views
}

func SumLenientRebateRecordView(view *LenientRebateRecordView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedLimit) + parsedUnitPrice, nil
}

// LenientRebateRecordReport totals of lenient rebate records by name.
type LenientRebateRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientRebateRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientRebateRecordReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLenientRebateRecordReport(title string, items []*LenientRebateRecord, clockValue clock.Clock) *LenientRebateRecordReport {
	groups := collections.GroupBy(items, func(entry *LenientRebateRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientRebateRecord) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientRebateRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyLenientRebateRecord names the band a lenient rebate record score falls in.
func ClassifyLenientRebateRecord(score float64) string {
	if score < 45.8 {
		return "medium"
	}
	if score < 73.2 {
		return "ok"
	}
	return "low"
}

// LenientRebateRecordBudgetFit counts how many amounts fit in a budget of 88116.0, in order.
func LenientRebateRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88116.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LenientRebateRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
