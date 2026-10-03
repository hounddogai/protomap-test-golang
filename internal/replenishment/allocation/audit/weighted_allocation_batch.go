package audit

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

// WeightedAllocationBatchStatus where a weighted allocation batch is in its life cycle.
type WeightedAllocationBatchStatus string

const (
	WeightedAllocationBatchStatusProposed  WeightedAllocationBatchStatus = "proposed"
	WeightedAllocationBatchStatusApproved  WeightedAllocationBatchStatus = "approved"
	WeightedAllocationBatchStatusRejected  WeightedAllocationBatchStatus = "rejected"
	WeightedAllocationBatchStatusWithdrawn WeightedAllocationBatchStatus = "withdrawn"
)

// WeightedAllocationBatch is a weighted allocation batch. Its code is unique within a tenant.
type WeightedAllocationBatch struct {
	Code      string
	Label     string
	UnitPrice float64
	Brand     string
	Region    string
	ShelfCode string
	EndsAt    int
	Pinned    bool
	Summary   string
	TaxCode   string
	Status    WeightedAllocationBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedAllocationBatch) IsTerminal() bool {
	switch w.Status {
	case WeightedAllocationBatchStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedAllocationBatch) CanMoveTo(next WeightedAllocationBatchStatus) bool {
	switch w.Status {
	case WeightedAllocationBatchStatusProposed:
		return next == WeightedAllocationBatchStatusWithdrawn
	case WeightedAllocationBatchStatusApproved:
		switch next {
		case WeightedAllocationBatchStatusRejected, WeightedAllocationBatchStatusWithdrawn:
			return true
		}
		return false
	case WeightedAllocationBatchStatusRejected:
		switch next {
		case WeightedAllocationBatchStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedAllocationBatch) MoveTo(next WeightedAllocationBatchStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted allocation batch %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedAllocationBatch) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WeightedAllocationBatch) WeightedExposure() float64 {
	return math.Round(float64(w.EndsAt)*w.UnitPrice*100) / 100
}

func (w *WeightedAllocationBatch) Copy() *WeightedAllocationBatch {
	return &WeightedAllocationBatch{
		Code:      w.Code,
		Label:     w.Label,
		UnitPrice: w.UnitPrice,
		Brand:     w.Brand,
		Region:    w.Region,
		ShelfCode: w.ShelfCode,
		EndsAt:    w.EndsAt,
		Pinned:    w.Pinned,
		Summary:   w.Summary,
		TaxCode:   w.TaxCode,
		Status:    w.Status,
	}
}

func (w *WeightedAllocationBatch) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWeightedAllocationBatch starts a weighted allocation batch in status proposed.
func NewWeightedAllocationBatch(code string, label string) *WeightedAllocationBatch {
	return &WeightedAllocationBatch{
		Code:      code,
		Label:     label,
		UnitPrice: 0.0,
		Brand:     "",
		Region:    "",
		ShelfCode: "",
		EndsAt:    0,
		Pinned:    false,
		Summary:   "",
		TaxCode:   "",
		Status:    WeightedAllocationBatchStatusProposed,
	}
}

// WeightedAllocationBatchRule is a rule a weighted allocation batch must pass. Check returns its problems, or
// none.
type WeightedAllocationBatchRule interface {
	Check(item *WeightedAllocationBatch) []string
}

type WeightedAllocationBatchCodePrefixRule struct {
	Prefix string
}

var _ WeightedAllocationBatchRule = (*WeightedAllocationBatchCodePrefixRule)(nil)

func (w *WeightedAllocationBatchCodePrefixRule) Check(item *WeightedAllocationBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedAllocationBatchPinnedGuardRule struct {
	Limit float64
}

var _ WeightedAllocationBatchRule = (*WeightedAllocationBatchPinnedGuardRule)(nil)

func (w *WeightedAllocationBatchPinnedGuardRule) Check(item *WeightedAllocationBatch) []string {
	if item.Pinned && item.UnitPrice > w.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while pinned", item.UnitPrice, w.Limit)}
	}
	return []string{}
}

type WeightedAllocationBatchEndsAtRangeRule struct {
	Min int
	Max int
}

var _ WeightedAllocationBatchRule = (*WeightedAllocationBatchEndsAtRangeRule)(nil)

func (w *WeightedAllocationBatchEndsAtRangeRule) Check(item *WeightedAllocationBatch) []string {
	value := item.EndsAt
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedAllocationBatchAllowedRegionRule struct {
	Allowed []string
}

var _ WeightedAllocationBatchRule = (*WeightedAllocationBatchAllowedRegionRule)(nil)

func (w *WeightedAllocationBatchAllowedRegionRule) Check(item *WeightedAllocationBatch) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is missing", item.Region)}
	}
	return []string{}
}

// WeightedAllocationBatchValidator runs every rule of a weighted allocation batch.
type WeightedAllocationBatchValidator struct {
	Rules []WeightedAllocationBatchRule
}

func (w *WeightedAllocationBatchValidator) Validate(item *WeightedAllocationBatch) []string {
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

func (w *WeightedAllocationBatchValidator) RequireValid(item *WeightedAllocationBatch) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedAllocationBatchValidator) ValidateAll(items []*WeightedAllocationBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedAllocationBatchValidator() *WeightedAllocationBatchValidator {
	return &WeightedAllocationBatchValidator{
		Rules: []WeightedAllocationBatchRule{
			&WeightedAllocationBatchCodePrefixRule{Prefix: "X"},
			&WeightedAllocationBatchPinnedGuardRule{Limit: 4.7},
			&WeightedAllocationBatchEndsAtRangeRule{Min: 64, Max: 1000},
			&WeightedAllocationBatchAllowedRegionRule{Allowed: []string{"pending"}},
		},
	}
}

// WeightedAllocationBatchStep is one step of the weighted allocation batch calculation.
type WeightedAllocationBatchStep interface {
	Describe() string
	Adjust(item *WeightedAllocationBatch, value float64) float64
}

type TieredWeightedAllocationBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedAllocationBatchStep = (*TieredWeightedAllocationBatchAdjuster)(nil)

func (twaba *TieredWeightedAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twaba.Bounds))
}

func (twaba *TieredWeightedAllocationBatchAdjuster) Adjust(item *WeightedAllocationBatch, value float64) float64 {
	for index := range len(twaba.Bounds) {
		if value <= twaba.Bounds[index] && index < len(twaba.Rates) {
			return value * twaba.Rates[index]
		}
	}
	return value
}

type FlaggedWeightedAllocationBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedAllocationBatchStep = (*FlaggedWeightedAllocationBatchAdjuster)(nil)

func (f *FlaggedWeightedAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedAllocationBatchAdjuster) Adjust(item *WeightedAllocationBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentWeightedAllocationBatchAdjuster struct {
	Percent float64
}

var _ WeightedAllocationBatchStep = (*PercentWeightedAllocationBatchAdjuster)(nil)

func (p *PercentWeightedAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedAllocationBatchAdjuster) Adjust(item *WeightedAllocationBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumWeightedAllocationBatchAdjuster struct {
	Minimum float64
}

var _ WeightedAllocationBatchStep = (*MinimumWeightedAllocationBatchAdjuster)(nil)

func (m *MinimumWeightedAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedAllocationBatchAdjuster) Adjust(item *WeightedAllocationBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionWeightedAllocationBatchAdjuster struct {
	Factors map[string]float64
}

var _ WeightedAllocationBatchStep = (*RegionWeightedAllocationBatchAdjuster)(nil)

func (r *RegionWeightedAllocationBatchAdjuster) Describe() string {
	return "by region"
}

func (r *RegionWeightedAllocationBatchAdjuster) Adjust(item *WeightedAllocationBatch, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type WeightedAllocationBatchEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ WeightedAllocationBatchStep = (*WeightedAllocationBatchEndsAtOffsetAdjuster)(nil)

func (w *WeightedAllocationBatchEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", w.Weight)
}

func (w *WeightedAllocationBatchEndsAtOffsetAdjuster) Adjust(item *WeightedAllocationBatch, value float64) float64 {
	return value + float64(item.EndsAt)*w.Weight
}

// WeightedAllocationBatchEngine runs the weighted allocation batch steps in order and keeps a trace of each.
type WeightedAllocationBatchEngine struct {
	Steps   []WeightedAllocationBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedAllocationBatchEngine) Evaluate(item *WeightedAllocationBatch) float64 {
	current := item.WeightedExposure()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedAllocationBatchEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedAllocationBatchEngine) EvaluateAll(items []*WeightedAllocationBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedAllocationBatchEngine(flagsValue *flags.Registry) *WeightedAllocationBatchEngine {
	return &WeightedAllocationBatchEngine{
		Steps: []WeightedAllocationBatchStep{
			&TieredWeightedAllocationBatchAdjuster{
				Bounds: []float64{1929.0, 4213.0, 6824.0, 7623.0},
				Rates:  []float64{0.98, 1.05, 1.08, 0.93},
			},
			&FlaggedWeightedAllocationBatchAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-allocation-batch-lenient",
				Percent: -4.1,
			},
			&PercentWeightedAllocationBatchAdjuster{Percent: -24.0},
			&MinimumWeightedAllocationBatchAdjuster{Minimum: 17.0},
			&RegionWeightedAllocationBatchAdjuster{Factors: map[string]float64{"east": 1.32}},
			&WeightedAllocationBatchEndsAtOffsetAdjuster{Weight: 1.45},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 12878.9,
	}
}

// WeightedAllocationBatchReport totals of weighted allocation batches by region.
type WeightedAllocationBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedAllocationBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedAllocationBatchReport) Render() string {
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

func BuildWeightedAllocationBatchReport(title string, items []*WeightedAllocationBatch, clockValue clock.Clock) *WeightedAllocationBatchReport {
	groups := collections.GroupBy(items, func(entry *WeightedAllocationBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedAllocationBatch) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedAllocationBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedAllocationBatchCode puts a weighted allocation batch code in its canonical WAB- form.
func NormalizeWeightedAllocationBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WAB-") {
		return clean
	}
	return fmt.Sprintf("WAB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// WeightedAllocationBatchBudgetFit counts how many amounts fit in a budget of 86491.0, in order.
func WeightedAllocationBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86491.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeWeightedAllocationBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
