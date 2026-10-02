package tier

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

// WishlistSummaryStatus where a wishlist summary is in its life cycle.
type WishlistSummaryStatus string

const (
	WishlistSummaryStatusPlanned    WishlistSummaryStatus = "planned"
	WishlistSummaryStatusScheduled  WishlistSummaryStatus = "scheduled"
	WishlistSummaryStatusInProgress WishlistSummaryStatus = "in_progress"
	WishlistSummaryStatusCompleted  WishlistSummaryStatus = "completed"
	WishlistSummaryStatusCancelled  WishlistSummaryStatus = "cancelled"
)

// WishlistSummary is one wishlist summary, with what the planners need to act on it.
type WishlistSummary struct {
	Code      string
	Label     string
	Limit     int
	Pinned    bool
	VendorID  string
	ShelfCode string
	Active    bool
	Segment   string
	GraceDays int
	Status    WishlistSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistSummary) IsTerminal() bool {
	switch w.Status {
	case WishlistSummaryStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistSummary) CanMoveTo(next WishlistSummaryStatus) bool {
	switch w.Status {
	case WishlistSummaryStatusPlanned:
		switch next {
		case WishlistSummaryStatusInProgress:
			return true
		}
		return false
	case WishlistSummaryStatusScheduled:
		switch next {
		case WishlistSummaryStatusCancelled:
			return true
		}
		return false
	case WishlistSummaryStatusInProgress:
		return next == WishlistSummaryStatusCancelled
	case WishlistSummaryStatusCompleted:
		return next == WishlistSummaryStatusCancelled
	}
	return false
}

func (w *WishlistSummary) MoveTo(next WishlistSummaryStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist summary %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "wishlist summary", w.Code)
}

func (w *WishlistSummary) ProjectedValue() float64 {
	return math.Round(float64(w.GraceDays)*float64(w.Limit)*100) / 100
}

func (w *WishlistSummary) Copy() *WishlistSummary {
	return &WishlistSummary{
		Code:      w.Code,
		Label:     w.Label,
		Limit:     w.Limit,
		Pinned:    w.Pinned,
		VendorID:  w.VendorID,
		ShelfCode: w.ShelfCode,
		Active:    w.Active,
		Segment:   w.Segment,
		GraceDays: w.GraceDays,
		Status:    w.Status,
	}
}

func (w *WishlistSummary) GroupKey() string {
	return text.Normalize(w.Segment)
}

// NewWishlistSummary starts a wishlist summary in status planned.
func NewWishlistSummary(code string, label string) *WishlistSummary {
	return &WishlistSummary{
		Code:      code,
		Label:     label,
		Limit:     0,
		Pinned:    false,
		VendorID:  "",
		ShelfCode: "",
		Active:    false,
		Segment:   "",
		GraceDays: 0,
		Status:    WishlistSummaryStatusPlanned,
	}
}

// WishlistSummaryRule is a rule a wishlist summary must pass. Check returns its problems, or none.
type WishlistSummaryRule interface {
	Check(item *WishlistSummary) []string
}

type WishlistSummaryLimitRangeRule struct {
	Min int
	Max int
}

var _ WishlistSummaryRule = (*WishlistSummaryLimitRangeRule)(nil)

func (w *WishlistSummaryLimitRangeRule) Check(item *WishlistSummary) []string {
	value := item.Limit
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistSummaryRequiredShelfCodeRule struct {
	Message string
}

var _ WishlistSummaryRule = (*WishlistSummaryRequiredShelfCodeRule)(nil)

func (w *WishlistSummaryRequiredShelfCodeRule) Check(item *WishlistSummary) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistSummaryPinnedGuardRule struct {
	Limit int
}

var _ WishlistSummaryRule = (*WishlistSummaryPinnedGuardRule)(nil)

func (w *WishlistSummaryPinnedGuardRule) Check(item *WishlistSummary) []string {
	if item.Pinned && item.Limit > w.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while pinned", item.Limit, w.Limit)}
	}
	return []string{}
}

type WishlistSummaryShelfCodeLengthRule struct {
	MaxLength int
}

var _ WishlistSummaryRule = (*WishlistSummaryShelfCodeLengthRule)(nil)

func (w *WishlistSummaryShelfCodeLengthRule) Check(item *WishlistSummary) []string {
	size := len(item.ShelfCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistSummaryValidator runs every rule of a wishlist summary.
type WishlistSummaryValidator struct {
	Rules []WishlistSummaryRule
}

func (w *WishlistSummaryValidator) Validate(item *WishlistSummary) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistSummaryValidator) RequireValid(item *WishlistSummary) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistSummaryValidator) ValidateAll(items []*WishlistSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistSummaryValidator() *WishlistSummaryValidator {
	return &WishlistSummaryValidator{
		Rules: []WishlistSummaryRule{
			&WishlistSummaryLimitRangeRule{Min: 3600, Max: 3600},
			&WishlistSummaryRequiredShelfCodeRule{Message: "wishlist summary needs an entry"},
			&WishlistSummaryPinnedGuardRule{Limit: 3600},
			&WishlistSummaryShelfCodeLengthRule{MaxLength: 3600},
		},
	}
}

// WishlistSummaryAdjuster is one step of the wishlist summary calculation.
type WishlistSummaryAdjuster interface {
	Describe() string
	Adjust(item *WishlistSummary, value float64) float64
}

type RoundingWishlistSummaryAdjuster struct {
	Step float64
}

var _ WishlistSummaryAdjuster = (*RoundingWishlistSummaryAdjuster)(nil)

func (r *RoundingWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistSummaryAdjuster) Adjust(item *WishlistSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWishlistSummaryAdjuster struct {
	Minimum float64
}

var _ WishlistSummaryAdjuster = (*MinimumWishlistSummaryAdjuster)(nil)

func (m *MinimumWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistSummaryAdjuster) Adjust(item *WishlistSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWishlistSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistSummaryAdjuster = (*TieredWishlistSummaryAdjuster)(nil)

func (twsa *TieredWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsa.Bounds))
}

func (twsa *TieredWishlistSummaryAdjuster) Adjust(item *WishlistSummary, value float64) float64 {
	for index := range len(twsa.Bounds) {
		if value <= twsa.Bounds[index] && index < len(twsa.Rates) {
			return value * twsa.Rates[index]
		}
	}
	return value
}

type CapWishlistSummaryAdjuster struct {
	Cap float64
}

var _ WishlistSummaryAdjuster = (*CapWishlistSummaryAdjuster)(nil)

func (c *CapWishlistSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistSummaryAdjuster) Adjust(item *WishlistSummary, value float64) float64 {
	return min(value, c.Cap)
}

type WishlistSummaryLimitOffsetAdjuster struct {
	Weight float64
}

var _ WishlistSummaryAdjuster = (*WishlistSummaryLimitOffsetAdjuster)(nil)

func (w *WishlistSummaryLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", w.Weight)
}

func (w *WishlistSummaryLimitOffsetAdjuster) Adjust(item *WishlistSummary, value float64) float64 {
	return value + float64(item.Limit)*w.Weight
}

type SegmentWishlistSummaryAdjuster struct {
	Factors map[string]float64
}

var _ WishlistSummaryAdjuster = (*SegmentWishlistSummaryAdjuster)(nil)

func (s *SegmentWishlistSummaryAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentWishlistSummaryAdjuster) Adjust(item *WishlistSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WishlistSummaryEngine runs the wishlist summary steps in order and keeps a trace of each.
type WishlistSummaryEngine struct {
	Steps   []WishlistSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistSummaryEngine) Evaluate(item *WishlistSummary) float64 {
	current := item.ProjectedValue()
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

func (w *WishlistSummaryEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistSummaryEngine) EvaluateAll(items []*WishlistSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWishlistSummaryEngine() *WishlistSummaryEngine {
	return &WishlistSummaryEngine{
		Steps: []WishlistSummaryAdjuster{
			&RoundingWishlistSummaryAdjuster{Step: 1.0},
			&MinimumWishlistSummaryAdjuster{Minimum: 36.8},
			&TieredWishlistSummaryAdjuster{
				Bounds: []float64{736.0, 2673.0, 6818.0},
				Rates:  []float64{1.13, 0.86, 0.8},
			},
			&CapWishlistSummaryAdjuster{Cap: 21335.0},
			&WishlistSummaryLimitOffsetAdjuster{Weight: 0.77},
			&SegmentWishlistSummaryAdjuster{Factors: map[string]float64{"central": 0.98}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 88653.1,
	}
}

// WishlistSummaryReport totals of wishlist summaries by segment.
type WishlistSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistSummaryReport) Render() string {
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

func BuildWishlistSummaryReport(title string, items []*WishlistSummary, clockValue clock.Clock) *WishlistSummaryReport {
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
	return &WishlistSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// WishlistSummaryBudgetFit counts how many amounts fit in a budget of 3597.0, in order.
func WishlistSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3597.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func WishlistSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
