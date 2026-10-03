package lookbookcheckpoint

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

// LookbookRecordStatus where a lookbook record is in its life cycle.
type LookbookRecordStatus string

const (
	LookbookRecordStatusRequested LookbookRecordStatus = "requested"
	LookbookRecordStatusGranted   LookbookRecordStatus = "granted"
	LookbookRecordStatusRevoked   LookbookRecordStatus = "revoked"
	LookbookRecordStatusExpired   LookbookRecordStatus = "expired"
)

// LookbookRecord is one lookbook record, with what the planners need to act on it.
type LookbookRecord struct {
	Code            string
	Title           string
	DurationMinutes int
	Source          string
	Pinned          bool
	Notes           string
	Score           float64
	Brand           string
	Tags            []string
	ShelfCode       string
	Status          LookbookRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookRecord) IsTerminal() bool {
	switch l.Status {
	case LookbookRecordStatusExpired:
		return true
	}
	return false
}

func (l *LookbookRecord) CanMoveTo(next LookbookRecordStatus) bool {
	switch l.Status {
	case LookbookRecordStatusRequested:
		return next == LookbookRecordStatusGranted || next == LookbookRecordStatusExpired
	case LookbookRecordStatusGranted:
		switch next {
		case LookbookRecordStatusRevoked, LookbookRecordStatusExpired:
			return true
		}
		return false
	case LookbookRecordStatusRevoked:
		return next == LookbookRecordStatusExpired
	}
	return false
}

func (l *LookbookRecord) MoveTo(next LookbookRecordStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook record %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookRecord) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LookbookRecord) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LookbookRecord) AdjustedLoad() float64 {
	return math.Round((l.Score+float64(l.DurationMinutes))*100) / 100
}

func (l *LookbookRecord) Copy() *LookbookRecord {
	return &LookbookRecord{
		Code:            l.Code,
		Title:           l.Title,
		DurationMinutes: l.DurationMinutes,
		Source:          l.Source,
		Pinned:          l.Pinned,
		Notes:           l.Notes,
		Score:           l.Score,
		Brand:           l.Brand,
		Tags:            l.Tags,
		ShelfCode:       l.ShelfCode,
		Status:          l.Status,
	}
}

func (l *LookbookRecord) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLookbookRecord starts a lookbook record in status requested.
func NewLookbookRecord(code string, title string) *LookbookRecord {
	return &LookbookRecord{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Source:          "",
		Pinned:          false,
		Notes:           "",
		Score:           0.0,
		Brand:           "",
		Tags:            []string{},
		ShelfCode:       "",
		Status:          LookbookRecordStatusRequested,
	}
}

// LookbookRecordStep is one step of the lookbook record calculation.
type LookbookRecordStep interface {
	Describe() string
	Adjust(item *LookbookRecord, value float64) float64
}

type TieredLookbookRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookRecordStep = (*TieredLookbookRecordAdjuster)(nil)

func (tlra *TieredLookbookRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlra.Bounds))
}

func (tlra *TieredLookbookRecordAdjuster) Adjust(item *LookbookRecord, value float64) float64 {
	for index := range len(tlra.Bounds) {
		if value <= tlra.Bounds[index] && index < len(tlra.Rates) {
			return value * tlra.Rates[index]
		}
	}
	return value
}

type PercentLookbookRecordAdjuster struct {
	Percent float64
}

var _ LookbookRecordStep = (*PercentLookbookRecordAdjuster)(nil)

func (p *PercentLookbookRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookRecordAdjuster) Adjust(item *LookbookRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceLookbookRecordAdjuster struct {
	Factors map[string]float64
}

var _ LookbookRecordStep = (*SourceLookbookRecordAdjuster)(nil)

func (s *SourceLookbookRecordAdjuster) Describe() string {
	return "by source"
}

func (s *SourceLookbookRecordAdjuster) Adjust(item *LookbookRecord, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LookbookRecordEngine runs the lookbook record steps in order and keeps a trace of each.
type LookbookRecordEngine struct {
	Steps   []LookbookRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookRecordEngine) Evaluate(item *LookbookRecord) float64 {
	current := item.AdjustedLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookRecordEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookRecordEngine) EvaluateAll(items []*LookbookRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLookbookRecordEngine() *LookbookRecordEngine {
	return &LookbookRecordEngine{
		Steps: []LookbookRecordStep{
			&TieredLookbookRecordAdjuster{Bounds: []float64{2397.0, 7787.0}, Rates: []float64{0.99, 0.91}},
			&PercentLookbookRecordAdjuster{Percent: 10.1},
			&SourceLookbookRecordAdjuster{Factors: map[string]float64{"west": 0.77, "east": 1.17}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 4954.3,
	}
}

// LookbookRecordView how screens and exports show a lookbook record.
type LookbookRecordView struct {
	CodeText        string
	Title           string
	DurationMinutes string
	Source          string
	Pinned          string
	Notes           string
	Score           string
	Brand           string
	ShelfCode       string
	StatusLabel     string
}

func ToLookbookRecordView(item *LookbookRecord) *LookbookRecordView {
	return &LookbookRecordView{
		CodeText:        item.Code,
		Title:           text.Truncate(item.Title, 120),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Source:          item.Source,
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		Notes:           item.Notes,
		Score:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		Brand:           text.Truncate(item.Brand, 80),
		ShelfCode:       item.ShelfCode,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookRecordViews(items []*LookbookRecord) []*LookbookRecordView {
	views := []*LookbookRecordView{}
	for _, item := range items {
		views = append(views, ToLookbookRecordView(item))
	}
	return views
}

func SumLookbookRecordView(view *LookbookRecordView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedScore, nil
}

// LookbookRecordReport totals of lookbook records by source.
type LookbookRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookRecordReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLookbookRecordReport(title string, items []*LookbookRecord, clockValue clock.Clock) *LookbookRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &LookbookRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeLookbookRecordCode puts a lookbook record code in its canonical LR- form.
func NormalizeLookbookRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LR-") {
		return clean
	}
	return fmt.Sprintf("LR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LookbookRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
