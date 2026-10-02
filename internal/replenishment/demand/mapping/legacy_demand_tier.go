package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyDemandTierStatus where a legacy demand tier is in its life cycle.
type LegacyDemandTierStatus string

const (
	LegacyDemandTierStatusDraft     LegacyDemandTierStatus = "draft"
	LegacyDemandTierStatusPending   LegacyDemandTierStatus = "pending"
	LegacyDemandTierStatusActive    LegacyDemandTierStatus = "active"
	LegacyDemandTierStatusSuspended LegacyDemandTierStatus = "suspended"
	LegacyDemandTierStatusClosed    LegacyDemandTierStatus = "closed"
)

// LegacyDemandTier is the record of a legacy demand tier and its current status.
type LegacyDemandTier struct {
	Code      string
	Title     string
	TaxCode   string
	StartsAt  int
	Score     float64
	Ratio     float64
	ExpiresAt int
	PackSize  int
	Version   int
	Status    LegacyDemandTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyDemandTier) IsTerminal() bool {
	switch l.Status {
	case LegacyDemandTierStatusClosed:
		return true
	}
	return false
}

func (l *LegacyDemandTier) CanMoveTo(next LegacyDemandTierStatus) bool {
	switch l.Status {
	case LegacyDemandTierStatusDraft:
		switch next {
		case LegacyDemandTierStatusSuspended, LegacyDemandTierStatusClosed:
			return true
		}
		return false
	case LegacyDemandTierStatusPending:
		return next == LegacyDemandTierStatusSuspended || next == LegacyDemandTierStatusClosed
	case LegacyDemandTierStatusActive:
		switch next {
		case LegacyDemandTierStatusSuspended, LegacyDemandTierStatusClosed:
			return true
		}
		return false
	case LegacyDemandTierStatusSuspended:
		return next == LegacyDemandTierStatusClosed
	}
	return false
}

func (l *LegacyDemandTier) MoveTo(next LegacyDemandTierStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy demand tier %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	l.Version += 1
	return nil
}

func (l *LegacyDemandTier) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyDemandTier) AdjustedValue() float64 {
	return math.Round((l.Ratio+float64(l.ExpiresAt))*100) / 100
}

func (l *LegacyDemandTier) Copy() *LegacyDemandTier {
	return &LegacyDemandTier{
		Code:      l.Code,
		Title:     l.Title,
		TaxCode:   l.TaxCode,
		StartsAt:  l.StartsAt,
		Score:     l.Score,
		Ratio:     l.Ratio,
		ExpiresAt: l.ExpiresAt,
		PackSize:  l.PackSize,
		Version:   l.Version,
		Status:    l.Status,
	}
}

func (l *LegacyDemandTier) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyDemandTier starts a legacy demand tier in status draft.
func NewLegacyDemandTier(code string, title string) *LegacyDemandTier {
	return &LegacyDemandTier{
		Code:      code,
		Title:     title,
		TaxCode:   "",
		StartsAt:  0,
		Score:     0.0,
		Ratio:     0.0,
		ExpiresAt: 0,
		PackSize:  0,
		Version:   0,
		Status:    LegacyDemandTierStatusDraft,
	}
}

// LegacyDemandTierRule is a rule a legacy demand tier must pass. Check returns its problems, or none.
type LegacyDemandTierRule interface {
	Check(item *LegacyDemandTier) []string
}

type LegacyDemandTierCodeLengthRule struct {
	MaxLength int
}

var _ LegacyDemandTierRule = (*LegacyDemandTierCodeLengthRule)(nil)

func (l *LegacyDemandTierCodeLengthRule) Check(item *LegacyDemandTier) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyDemandTierCodePrefixRule struct {
	Prefix string
}

var _ LegacyDemandTierRule = (*LegacyDemandTierCodePrefixRule)(nil)

func (l *LegacyDemandTierCodePrefixRule) Check(item *LegacyDemandTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyDemandTierTitleLengthRule struct {
	MaxLength int
}

var _ LegacyDemandTierRule = (*LegacyDemandTierTitleLengthRule)(nil)

func (l *LegacyDemandTierTitleLengthRule) Check(item *LegacyDemandTier) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyDemandTierValidator runs every rule of a legacy demand tier.
type LegacyDemandTierValidator struct {
	Rules []LegacyDemandTierRule
}

func (l *LegacyDemandTierValidator) Validate(item *LegacyDemandTier) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyDemandTierValidator) RequireValid(item *LegacyDemandTier) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyDemandTierValidator) ValidateAll(items []*LegacyDemandTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyDemandTierValidator() *LegacyDemandTierValidator {
	return &LegacyDemandTierValidator{
		Rules: []LegacyDemandTierRule{
			&LegacyDemandTierCodeLengthRule{MaxLength: 1000},
			&LegacyDemandTierCodePrefixRule{Prefix: "ACM"},
			&LegacyDemandTierTitleLengthRule{MaxLength: 16},
		},
	}
}

// LegacyDemandTierModifier is one step of the legacy demand tier calculation.
type LegacyDemandTierModifier interface {
	Describe() string
	Adjust(item *LegacyDemandTier, value float64) float64
}

type FlaggedLegacyDemandTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyDemandTierModifier = (*FlaggedLegacyDemandTierAdjuster)(nil)

func (f *FlaggedLegacyDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyDemandTierAdjuster) Adjust(item *LegacyDemandTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLegacyDemandTierAdjuster struct {
	Step float64
}

var _ LegacyDemandTierModifier = (*RoundingLegacyDemandTierAdjuster)(nil)

func (r *RoundingLegacyDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyDemandTierAdjuster) Adjust(item *LegacyDemandTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLegacyDemandTierAdjuster struct {
	Minimum float64
}

var _ LegacyDemandTierModifier = (*MinimumLegacyDemandTierAdjuster)(nil)

func (m *MinimumLegacyDemandTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyDemandTierAdjuster) Adjust(item *LegacyDemandTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LegacyDemandTierVersionOffsetAdjuster struct {
	Weight float64
}

var _ LegacyDemandTierModifier = (*LegacyDemandTierVersionOffsetAdjuster)(nil)

func (l *LegacyDemandTierVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", l.Weight)
}

func (l *LegacyDemandTierVersionOffsetAdjuster) Adjust(item *LegacyDemandTier, value float64) float64 {
	return value + float64(item.Version)*l.Weight
}

type TitleLegacyDemandTierAdjuster struct {
	Factors map[string]float64
}

var _ LegacyDemandTierModifier = (*TitleLegacyDemandTierAdjuster)(nil)

func (tldta *TitleLegacyDemandTierAdjuster) Describe() string {
	return "by title"
}

func (tldta *TitleLegacyDemandTierAdjuster) Adjust(item *LegacyDemandTier, value float64) float64 {
	factor, ok := tldta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LegacyDemandTierEngine runs the legacy demand tier steps in order and keeps a trace of each.
type LegacyDemandTierEngine struct {
	Steps   []LegacyDemandTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyDemandTierEngine) Run(item *LegacyDemandTier) float64 {
	current := item.AdjustedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyDemandTierEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyDemandTierEngine) EvaluateAll(items []*LegacyDemandTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyDemandTierEngine(flagsValue *flags.Registry) *LegacyDemandTierEngine {
	return &LegacyDemandTierEngine{
		Steps: []LegacyDemandTierModifier{
			&FlaggedLegacyDemandTierAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-demand-tier-seasonal",
				Percent: -10.0,
			},
			&RoundingLegacyDemandTierAdjuster{Step: 0.1},
			&MinimumLegacyDemandTierAdjuster{Minimum: 45.0},
			&LegacyDemandTierVersionOffsetAdjuster{Weight: 0.74},
			&TitleLegacyDemandTierAdjuster{
				Factors: map[string]float64{"north": 1.35, "south": 1.36, "retail": 0.71},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 27720.4,
	}
}

// LegacyDemandTierView how screens and exports show a legacy demand tier.
type LegacyDemandTierView struct {
	Code          string
	Title         string
	TaxCode       string
	StartsAt      string
	Score         string
	Ratio         string
	ExpiresAtText string
	PackSize      string
	Version       string
	StatusLabel   string
}

func ToLegacyDemandTierView(item *LegacyDemandTier) *LegacyDemandTierView {
	return &LegacyDemandTierView{
		Code:          text.Truncate(item.Code, 40),
		Title:         text.Truncate(item.Title, 64),
		TaxCode:       item.TaxCode,
		StartsAt:      strconv.Itoa(item.StartsAt),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		PackSize:      strconv.Itoa(item.PackSize),
		Version:       strconv.Itoa(item.Version),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyDemandTierViews(items []*LegacyDemandTier) []*LegacyDemandTierView {
	views := []*LegacyDemandTierView{}
	for _, item := range items {
		views = append(views, ToLegacyDemandTierView(item))
	}
	return views
}

func SumLegacyDemandTierView(view *LegacyDemandTierView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedStartsAt) + parsedScore + parsedRatio, nil
}

// LegacyDemandTierReport totals of legacy demand tiers by title.
type LegacyDemandTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyDemandTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyDemandTierReport) Render() string {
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

func BuildLegacyDemandTierReport(title string, items []*LegacyDemandTier, clockValue clock.Clock) *LegacyDemandTierReport {
	groups := collections.GroupBy(items, func(entry *LegacyDemandTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyDemandTier) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyDemandTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeLegacyDemandTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyLegacyDemandTier names the band a legacy demand tier score falls in.
func ClassifyLegacyDemandTier(score float64) string {
	if score < 17.0 {
		return "ok"
	}
	if score < 29.7 {
		return "critical"
	}
	if score < 59.5 {
		return "low"
	}
	if score < 93.8 {
		return "medium"
	}
	return "watch"
}
