package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedListingRecordStatus where a weighted listing record is in its life cycle.
type WeightedListingRecordStatus string

const (
	WeightedListingRecordStatusNew     WeightedListingRecordStatus = "new"
	WeightedListingRecordStatusQueued  WeightedListingRecordStatus = "queued"
	WeightedListingRecordStatusRunning WeightedListingRecordStatus = "running"
	WeightedListingRecordStatusDone    WeightedListingRecordStatus = "done"
	WeightedListingRecordStatusFailed  WeightedListingRecordStatus = "failed"
)

// WeightedListingRecord is a weighted listing record as the listing team keeps it.
type WeightedListingRecord struct {
	Code     string
	Name     string
	Brand    string
	Region   string
	Quantity int
	Status   WeightedListingRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedListingRecord) IsTerminal() bool {
	switch w.Status {
	case WeightedListingRecordStatusFailed:
		return true
	}
	return false
}

func (w *WeightedListingRecord) CanMoveTo(next WeightedListingRecordStatus) bool {
	switch w.Status {
	case WeightedListingRecordStatusNew:
		switch next {
		case WeightedListingRecordStatusDone, WeightedListingRecordStatusFailed:
			return true
		}
		return false
	case WeightedListingRecordStatusQueued:
		return next == WeightedListingRecordStatusDone || next == WeightedListingRecordStatusFailed
	case WeightedListingRecordStatusRunning:
		return next == WeightedListingRecordStatusFailed
	case WeightedListingRecordStatusDone:
		return next == WeightedListingRecordStatusFailed
	}
	return false
}

func (w *WeightedListingRecord) MoveTo(next WeightedListingRecordStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted listing record %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedListingRecord) Label() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Name)
}

func (w *WeightedListingRecord) MeasuredValue() float64 {
	return float64(w.Quantity)
}

func (w *WeightedListingRecord) Copy() *WeightedListingRecord {
	return &WeightedListingRecord{
		Code:     w.Code,
		Name:     w.Name,
		Brand:    w.Brand,
		Region:   w.Region,
		Quantity: w.Quantity,
		Status:   w.Status,
	}
}

func (w *WeightedListingRecord) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWeightedListingRecord starts a weighted listing record in status new.
func NewWeightedListingRecord(code string, name string) *WeightedListingRecord {
	return &WeightedListingRecord{
		Code:     code,
		Name:     name,
		Brand:    "",
		Region:   "",
		Quantity: 0,
		Status:   WeightedListingRecordStatusNew,
	}
}

// WeightedListingRecordRule is a rule a weighted listing record must pass. Check returns its problems, or
// none.
type WeightedListingRecordRule interface {
	Check(item *WeightedListingRecord) []string
}

type WeightedListingRecordCodeLengthRule struct {
	MaxLength int
}

var _ WeightedListingRecordRule = (*WeightedListingRecordCodeLengthRule)(nil)

func (w *WeightedListingRecordCodeLengthRule) Check(item *WeightedListingRecord) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedListingRecordRequiredRegionRule struct {
	Message string
}

var _ WeightedListingRecordRule = (*WeightedListingRecordRequiredRegionRule)(nil)

func (w *WeightedListingRecordRequiredRegionRule) Check(item *WeightedListingRecord) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedListingRecordQuantityRangeRule struct {
	Min int
	Max int
}

var _ WeightedListingRecordRule = (*WeightedListingRecordQuantityRangeRule)(nil)

func (w *WeightedListingRecordQuantityRangeRule) Check(item *WeightedListingRecord) []string {
	value := item.Quantity
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedListingRecordNameLengthRule struct {
	MaxLength int
}

var _ WeightedListingRecordRule = (*WeightedListingRecordNameLengthRule)(nil)

func (w *WeightedListingRecordNameLengthRule) Check(item *WeightedListingRecord) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedListingRecordValidator runs every rule of a weighted listing record.
type WeightedListingRecordValidator struct {
	Rules []WeightedListingRecordRule
}

func (w *WeightedListingRecordValidator) Validate(item *WeightedListingRecord) []string {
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

func (w *WeightedListingRecordValidator) RequireValid(item *WeightedListingRecord) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedListingRecordValidator) ValidateAll(items []*WeightedListingRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedListingRecordValidator() *WeightedListingRecordValidator {
	return &WeightedListingRecordValidator{
		Rules: []WeightedListingRecordRule{
			&WeightedListingRecordCodeLengthRule{MaxLength: 255},
			&WeightedListingRecordRequiredRegionRule{Message: "weighted listing record needs a value"},
			&WeightedListingRecordQuantityRangeRule{Min: 255, Max: 1000},
			&WeightedListingRecordNameLengthRule{MaxLength: 64},
		},
	}
}

// WeightedListingRecordAdjuster is one step of the weighted listing record calculation.
type WeightedListingRecordAdjuster interface {
	Describe() string
	Adjust(item *WeightedListingRecord, value float64) float64
}

type PercentWeightedListingRecordAdjuster struct {
	Percent float64
}

var _ WeightedListingRecordAdjuster = (*PercentWeightedListingRecordAdjuster)(nil)

func (p *PercentWeightedListingRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedListingRecordAdjuster) Adjust(item *WeightedListingRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedListingRecordAdjuster struct {
	Step float64
}

var _ WeightedListingRecordAdjuster = (*RoundingWeightedListingRecordAdjuster)(nil)

func (r *RoundingWeightedListingRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedListingRecordAdjuster) Adjust(item *WeightedListingRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedWeightedListingRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedListingRecordAdjuster = (*FlaggedWeightedListingRecordAdjuster)(nil)

func (f *FlaggedWeightedListingRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedListingRecordAdjuster) Adjust(item *WeightedListingRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// WeightedListingRecordEngine runs the weighted listing record steps in order and keeps a trace of each.
type WeightedListingRecordEngine struct {
	Steps   []WeightedListingRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedListingRecordEngine) Compute(item *WeightedListingRecord) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedListingRecordEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedListingRecordEngine) EvaluateAll(items []*WeightedListingRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedListingRecordEngine(flagsValue *flags.Registry) *WeightedListingRecordEngine {
	return &WeightedListingRecordEngine{
		Steps: []WeightedListingRecordAdjuster{
			&PercentWeightedListingRecordAdjuster{Percent: 4.7},
			&RoundingWeightedListingRecordAdjuster{Step: 1.0},
			&FlaggedWeightedListingRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-listing-record-tiered",
				Percent: -4.6,
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 66398.6,
	}
}

// WeightedListingRecordView how screens and exports show a weighted listing record.
type WeightedListingRecordView struct {
	CodeText    string
	NameText    string
	Brand       string
	Region      string
	Quantity    string
	StatusLabel string
}

func ToWeightedListingRecordView(item *WeightedListingRecord) *WeightedListingRecordView {
	return &WeightedListingRecordView{
		CodeText:    text.Truncate(item.Code, 120),
		NameText:    item.Name,
		Brand:       item.Brand,
		Region:      text.Truncate(item.Region, 120),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedListingRecordViews(items []*WeightedListingRecord) []*WeightedListingRecordView {
	views := []*WeightedListingRecordView{}
	for _, item := range items {
		views = append(views, ToWeightedListingRecordView(item))
	}
	return views
}

func SumWeightedListingRecordView(view *WeightedListingRecordView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// WeightedListingRecordReport totals of weighted listing records by region.
type WeightedListingRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedListingRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedListingRecordReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"region", "count", "total", "share"})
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

func BuildWeightedListingRecordReport(title string, items []*WeightedListingRecord, clockValue clock.Clock) *WeightedListingRecordReport {
	groups := collections.GroupBy(items, func(entry *WeightedListingRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedListingRecord) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedListingRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func WeightedListingRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func WeightedListingRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
