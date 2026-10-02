package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalCatalogFeedRecordStatus where a global catalog feed record is in its life cycle.
type GlobalCatalogFeedRecordStatus string

const (
	GlobalCatalogFeedRecordStatusDraft     GlobalCatalogFeedRecordStatus = "draft"
	GlobalCatalogFeedRecordStatusPending   GlobalCatalogFeedRecordStatus = "pending"
	GlobalCatalogFeedRecordStatusActive    GlobalCatalogFeedRecordStatus = "active"
	GlobalCatalogFeedRecordStatusSuspended GlobalCatalogFeedRecordStatus = "suspended"
	GlobalCatalogFeedRecordStatusClosed    GlobalCatalogFeedRecordStatus = "closed"
)

// GlobalCatalogFeedRecord is a global catalog feed record. Its code is unique within a tenant.
type GlobalCatalogFeedRecord struct {
	Code            string
	Label           string
	Archived        bool
	DurationMinutes int
	Approved        bool
	Locale          string
	Attributes      map[string]string
	Ratio           float64
	Description     string
	Checksum        string
	Status          GlobalCatalogFeedRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCatalogFeedRecord) IsTerminal() bool {
	switch g.Status {
	case GlobalCatalogFeedRecordStatusClosed:
		return true
	}
	return false
}

func (g *GlobalCatalogFeedRecord) CanMoveTo(next GlobalCatalogFeedRecordStatus) bool {
	switch g.Status {
	case GlobalCatalogFeedRecordStatusDraft:
		switch next {
		case GlobalCatalogFeedRecordStatusActive:
			return true
		}
		return false
	case GlobalCatalogFeedRecordStatusPending:
		switch next {
		case GlobalCatalogFeedRecordStatusSuspended, GlobalCatalogFeedRecordStatusClosed:
			return true
		}
		return false
	case GlobalCatalogFeedRecordStatusActive:
		switch next {
		case GlobalCatalogFeedRecordStatusClosed:
			return true
		}
		return false
	case GlobalCatalogFeedRecordStatusSuspended:
		switch next {
		case GlobalCatalogFeedRecordStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalCatalogFeedRecord) MoveTo(next GlobalCatalogFeedRecordStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global catalog feed record %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalCatalogFeedRecord) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Label)
}

func (g *GlobalCatalogFeedRecord) Attribute(key string, fallback string) string {
	found, ok := g.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (g *GlobalCatalogFeedRecord) AdjustedExposure() float64 {
	return math.Round((g.Ratio-float64(g.DurationMinutes))*100) / 100
}

func (g *GlobalCatalogFeedRecord) Copy() *GlobalCatalogFeedRecord {
	return &GlobalCatalogFeedRecord{
		Code:            g.Code,
		Label:           g.Label,
		Archived:        g.Archived,
		DurationMinutes: g.DurationMinutes,
		Approved:        g.Approved,
		Locale:          g.Locale,
		Attributes:      g.Attributes,
		Ratio:           g.Ratio,
		Description:     g.Description,
		Checksum:        g.Checksum,
		Status:          g.Status,
	}
}

func (g *GlobalCatalogFeedRecord) GroupKey() string {
	return text.Normalize(g.Locale)
}

// NewGlobalCatalogFeedRecord starts a global catalog feed record in status draft.
func NewGlobalCatalogFeedRecord(code string, label string) *GlobalCatalogFeedRecord {
	return &GlobalCatalogFeedRecord{
		Code:            code,
		Label:           label,
		Archived:        false,
		DurationMinutes: 0,
		Approved:        false,
		Locale:          "",
		Attributes:      map[string]string{},
		Ratio:           0.0,
		Description:     "",
		Checksum:        "",
		Status:          GlobalCatalogFeedRecordStatusDraft,
	}
}

// GlobalCatalogFeedRecordFactor is one step of the global catalog feed record calculation.
type GlobalCatalogFeedRecordFactor interface {
	Describe() string
	Adjust(item *GlobalCatalogFeedRecord, value float64) float64
}

type PercentGlobalCatalogFeedRecordAdjuster struct {
	Percent float64
}

var _ GlobalCatalogFeedRecordFactor = (*PercentGlobalCatalogFeedRecordAdjuster)(nil)

func (p *PercentGlobalCatalogFeedRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalCatalogFeedRecordAdjuster) Adjust(item *GlobalCatalogFeedRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalCatalogFeedRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalCatalogFeedRecordFactor = (*FlaggedGlobalCatalogFeedRecordAdjuster)(nil)

func (f *FlaggedGlobalCatalogFeedRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalCatalogFeedRecordAdjuster) Adjust(item *GlobalCatalogFeedRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocaleGlobalCatalogFeedRecordAdjuster struct {
	Factors map[string]float64
}

var _ GlobalCatalogFeedRecordFactor = (*LocaleGlobalCatalogFeedRecordAdjuster)(nil)

func (l *LocaleGlobalCatalogFeedRecordAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleGlobalCatalogFeedRecordAdjuster) Adjust(item *GlobalCatalogFeedRecord, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// GlobalCatalogFeedRecordEngine runs the global catalog feed record steps in order and keeps a trace of each.
type GlobalCatalogFeedRecordEngine struct {
	Steps   []GlobalCatalogFeedRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCatalogFeedRecordEngine) Evaluate(item *GlobalCatalogFeedRecord) float64 {
	current := item.AdjustedExposure()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalCatalogFeedRecordEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCatalogFeedRecordEngine) EvaluateAll(items []*GlobalCatalogFeedRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalCatalogFeedRecordEngine(flagsValue *flags.Registry) *GlobalCatalogFeedRecordEngine {
	return &GlobalCatalogFeedRecordEngine{
		Steps: []GlobalCatalogFeedRecordFactor{
			&PercentGlobalCatalogFeedRecordAdjuster{Percent: -0.8},
			&FlaggedGlobalCatalogFeedRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "global-catalog-feed-record-capped",
				Percent: -4.0,
			},
			&LocaleGlobalCatalogFeedRecordAdjuster{
				Factors: map[string]float64{"south": 0.71, "east": 0.88, "online": 1.22},
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 87463.6,
	}
}

// GlobalCatalogFeedRecordView how screens and exports show a global catalog feed record.
type GlobalCatalogFeedRecordView struct {
	Code                string
	Label               string
	Archived            string
	DurationMinutesText string
	Approved            string
	Locale              string
	RatioText           string
	DescriptionText     string
	Checksum            string
	StatusLabel         string
}

func ToGlobalCatalogFeedRecordView(item *GlobalCatalogFeedRecord) *GlobalCatalogFeedRecordView {
	return &GlobalCatalogFeedRecordView{
		Code:                text.Truncate(item.Code, 64),
		Label:               text.Truncate(item.Label, 80),
		Archived:            fmt.Sprintf("%v", item.Archived),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Approved:            fmt.Sprintf("%v", item.Approved),
		Locale:              item.Locale,
		RatioText:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		DescriptionText:     item.Description,
		Checksum:            text.Truncate(item.Checksum, 80),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCatalogFeedRecordViews(items []*GlobalCatalogFeedRecord) []*GlobalCatalogFeedRecordView {
	views := []*GlobalCatalogFeedRecordView{}
	for _, item := range items {
		views = append(views, ToGlobalCatalogFeedRecordView(item))
	}
	return views
}

func SumGlobalCatalogFeedRecordView(view *GlobalCatalogFeedRecordView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedRatio, nil
}

// GlobalCatalogFeedRecordReport totals of global catalog feed records by locale.
type GlobalCatalogFeedRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCatalogFeedRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCatalogFeedRecordReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCatalogFeedRecordReport(title string, items []*GlobalCatalogFeedRecord, clockValue clock.Clock) *GlobalCatalogFeedRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &GlobalCatalogFeedRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeGlobalCatalogFeedRecord runs the default retry policy against a probe that succeeds late.
func ProbeGlobalCatalogFeedRecord() int {
	policy := retry.DefaultPolicy("global-catalog-feed-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeGlobalCatalogFeedRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
