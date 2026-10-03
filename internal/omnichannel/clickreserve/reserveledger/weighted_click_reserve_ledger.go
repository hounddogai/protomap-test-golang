// Package reserveledger holds the weighted click reserve ledger records of omnichannel's click reserve work,
// and the rules, stores, and calculations around them.
package reserveledger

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

// WeightedClickReserveLedgerStatus where a weighted click reserve ledger is in its life cycle.
type WeightedClickReserveLedgerStatus string

const (
	WeightedClickReserveLedgerStatusCreated   WeightedClickReserveLedgerStatus = "created"
	WeightedClickReserveLedgerStatusValidated WeightedClickReserveLedgerStatus = "validated"
	WeightedClickReserveLedgerStatusPublished WeightedClickReserveLedgerStatus = "published"
	WeightedClickReserveLedgerStatusRetired   WeightedClickReserveLedgerStatus = "retired"
)

// WeightedClickReserveLedger is the record of a weighted click reserve ledger and its current status.
type WeightedClickReserveLedger struct {
	Code       string
	Title      string
	WindowDays int
	Segment    string
	Phone      string
	PackSize   int
	Status     WeightedClickReserveLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedClickReserveLedger) IsTerminal() bool {
	switch w.Status {
	case WeightedClickReserveLedgerStatusRetired:
		return true
	}
	return false
}

func (w *WeightedClickReserveLedger) CanMoveTo(next WeightedClickReserveLedgerStatus) bool {
	switch w.Status {
	case WeightedClickReserveLedgerStatusCreated:
		return next == WeightedClickReserveLedgerStatusValidated || next == WeightedClickReserveLedgerStatusRetired
	case WeightedClickReserveLedgerStatusValidated:
		switch next {
		case WeightedClickReserveLedgerStatusPublished, WeightedClickReserveLedgerStatusRetired:
			return true
		}
		return false
	case WeightedClickReserveLedgerStatusPublished:
		switch next {
		case WeightedClickReserveLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedClickReserveLedger) MoveTo(next WeightedClickReserveLedgerStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted click reserve ledger %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedClickReserveLedger) Label() string {
	return fmt.Sprintf("%v %v", "weighted click reserve ledger", w.Code)
}

func (w *WeightedClickReserveLedger) ProjectedLoad() float64 {
	return math.Round(float64(w.WindowDays)*float64(w.PackSize)*100) / 100
}

func (w *WeightedClickReserveLedger) Copy() *WeightedClickReserveLedger {
	return &WeightedClickReserveLedger{
		Code:       w.Code,
		Title:      w.Title,
		WindowDays: w.WindowDays,
		Segment:    w.Segment,
		Phone:      w.Phone,
		PackSize:   w.PackSize,
		Status:     w.Status,
	}
}

func (w *WeightedClickReserveLedger) GroupKey() string {
	return text.Normalize(w.Segment)
}

// NewWeightedClickReserveLedger starts a weighted click reserve ledger in status created.
func NewWeightedClickReserveLedger(code string, title string) *WeightedClickReserveLedger {
	return &WeightedClickReserveLedger{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Segment:    "",
		Phone:      "",
		PackSize:   0,
		Status:     WeightedClickReserveLedgerStatusCreated,
	}
}

// WeightedClickReserveLedgerRule is a rule a weighted click reserve ledger must pass. Check returns its
// problems, or none.
type WeightedClickReserveLedgerRule interface {
	Check(item *WeightedClickReserveLedger) []string
}

type WeightedClickReserveLedgerPhoneLengthRule struct {
	MaxLength int
}

var _ WeightedClickReserveLedgerRule = (*WeightedClickReserveLedgerPhoneLengthRule)(nil)

func (w *WeightedClickReserveLedgerPhoneLengthRule) Check(item *WeightedClickReserveLedger) []string {
	size := len(item.Phone)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedClickReserveLedgerRequiredCodeRule struct {
	Message string
}

var _ WeightedClickReserveLedgerRule = (*WeightedClickReserveLedgerRequiredCodeRule)(nil)

func (w *WeightedClickReserveLedgerRequiredCodeRule) Check(item *WeightedClickReserveLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedClickReserveLedgerRequiredTitleRule struct {
	Message string
}

var _ WeightedClickReserveLedgerRule = (*WeightedClickReserveLedgerRequiredTitleRule)(nil)

func (w *WeightedClickReserveLedgerRequiredTitleRule) Check(item *WeightedClickReserveLedger) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedClickReserveLedgerRequiredSegmentRule struct {
	Message string
}

var _ WeightedClickReserveLedgerRule = (*WeightedClickReserveLedgerRequiredSegmentRule)(nil)

func (w *WeightedClickReserveLedgerRequiredSegmentRule) Check(item *WeightedClickReserveLedger) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedClickReserveLedgerValidator runs every rule of a weighted click reserve ledger.
type WeightedClickReserveLedgerValidator struct {
	Rules []WeightedClickReserveLedgerRule
}

func (w *WeightedClickReserveLedgerValidator) Validate(item *WeightedClickReserveLedger) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedClickReserveLedgerValidator) RequireValid(item *WeightedClickReserveLedger) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedClickReserveLedgerValidator) ValidateAll(items []*WeightedClickReserveLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedClickReserveLedgerValidator() *WeightedClickReserveLedgerValidator {
	return &WeightedClickReserveLedgerValidator{
		Rules: []WeightedClickReserveLedgerRule{
			&WeightedClickReserveLedgerPhoneLengthRule{MaxLength: 3600},
			&WeightedClickReserveLedgerRequiredCodeRule{Message: "weighted click reserve ledger needs an entry"},
			&WeightedClickReserveLedgerRequiredTitleRule{Message: "weighted click reserve ledger needs a value"},
			&WeightedClickReserveLedgerRequiredSegmentRule{
				Message: "weighted click reserve ledger needs an entry",
			},
		},
	}
}

// WeightedClickReserveLedgerStep is one step of the weighted click reserve ledger calculation.
type WeightedClickReserveLedgerStep interface {
	Describe() string
	Adjust(item *WeightedClickReserveLedger, value float64) float64
}

type RoundingWeightedClickReserveLedgerAdjuster struct {
	Step float64
}

var _ WeightedClickReserveLedgerStep = (*RoundingWeightedClickReserveLedgerAdjuster)(nil)

func (r *RoundingWeightedClickReserveLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedClickReserveLedgerAdjuster) Adjust(item *WeightedClickReserveLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedWeightedClickReserveLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedClickReserveLedgerStep = (*FlaggedWeightedClickReserveLedgerAdjuster)(nil)

func (f *FlaggedWeightedClickReserveLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedClickReserveLedgerAdjuster) Adjust(item *WeightedClickReserveLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentWeightedClickReserveLedgerAdjuster struct {
	Percent float64
}

var _ WeightedClickReserveLedgerStep = (*PercentWeightedClickReserveLedgerAdjuster)(nil)

func (p *PercentWeightedClickReserveLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedClickReserveLedgerAdjuster) Adjust(item *WeightedClickReserveLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentWeightedClickReserveLedgerAdjuster struct {
	Factors map[string]float64
}

var _ WeightedClickReserveLedgerStep = (*SegmentWeightedClickReserveLedgerAdjuster)(nil)

func (s *SegmentWeightedClickReserveLedgerAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentWeightedClickReserveLedgerAdjuster) Adjust(item *WeightedClickReserveLedger, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type WeightedClickReserveLedgerWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ WeightedClickReserveLedgerStep = (*WeightedClickReserveLedgerWindowDaysOffsetAdjuster)(nil)

func (w *WeightedClickReserveLedgerWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", w.Weight)
}

func (w *WeightedClickReserveLedgerWindowDaysOffsetAdjuster) Adjust(item *WeightedClickReserveLedger, value float64) float64 {
	return value + float64(item.WindowDays)*w.Weight
}

// WeightedClickReserveLedgerEngine runs the weighted click reserve ledger steps in order and keeps a trace of
// each.
type WeightedClickReserveLedgerEngine struct {
	Steps   []WeightedClickReserveLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedClickReserveLedgerEngine) Price(item *WeightedClickReserveLedger) float64 {
	current := item.ProjectedLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedClickReserveLedgerEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedClickReserveLedgerEngine) EvaluateAll(items []*WeightedClickReserveLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedClickReserveLedgerEngine(flagsValue *flags.Registry) *WeightedClickReserveLedgerEngine {
	return &WeightedClickReserveLedgerEngine{
		Steps: []WeightedClickReserveLedgerStep{
			&RoundingWeightedClickReserveLedgerAdjuster{Step: 1.0},
			&FlaggedWeightedClickReserveLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-click-reserve-ledger-weighted",
				Percent: -4.2,
			},
			&PercentWeightedClickReserveLedgerAdjuster{Percent: 6.6},
			&SegmentWeightedClickReserveLedgerAdjuster{
				Factors: map[string]float64{"retail": 1.16, "central": 0.73, "online": 1.12},
			},
			&WeightedClickReserveLedgerWindowDaysOffsetAdjuster{Weight: 1.19},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 72913.9,
	}
}

// WeightedClickReserveLedgerView how screens and exports show a weighted click reserve ledger.
type WeightedClickReserveLedgerView struct {
	Code        string
	Title       string
	WindowDays  string
	SegmentText string
	Phone       string
	PackSize    string
	StatusLabel string
}

func ToWeightedClickReserveLedgerView(item *WeightedClickReserveLedger) *WeightedClickReserveLedgerView {
	return &WeightedClickReserveLedgerView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		SegmentText: item.Segment,
		Phone:       item.Phone,
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedClickReserveLedgerViews(items []*WeightedClickReserveLedger) []*WeightedClickReserveLedgerView {
	views := []*WeightedClickReserveLedgerView{}
	for _, item := range items {
		views = append(views, ToWeightedClickReserveLedgerView(item))
	}
	return views
}

func SumWeightedClickReserveLedgerView(view *WeightedClickReserveLedgerView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedPackSize), nil
}

// WeightedClickReserveLedgerReport totals of weighted click reserve ledgers by segment.
type WeightedClickReserveLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedClickReserveLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedClickReserveLedgerReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedClickReserveLedgerReport(title string, items []*WeightedClickReserveLedger, clockValue clock.Clock) *WeightedClickReserveLedgerReport {
	groups := collections.GroupBy(items, func(entry *WeightedClickReserveLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedClickReserveLedger) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedClickReserveLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedClickReserveLedgerCode puts a weighted click reserve ledger code in its canonical WCRL-
// form.
func NormalizeWeightedClickReserveLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WCRL-") {
		return clean
	}
	return fmt.Sprintf("WCRL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWeightedClickReserveLedger runs the default retry policy against a probe that succeeds late.
func ProbeWeightedClickReserveLedger() int {
	policy := retry.DefaultPolicy("weighted-click-reserve-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeWeightedClickReserveLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WeightedClickReserveLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
