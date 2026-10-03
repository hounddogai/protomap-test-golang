package schedule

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

// WeightedWishlistTierStatus where a weighted wishlist tier is in its life cycle.
type WeightedWishlistTierStatus string

const (
	WeightedWishlistTierStatusNew     WeightedWishlistTierStatus = "new"
	WeightedWishlistTierStatusQueued  WeightedWishlistTierStatus = "queued"
	WeightedWishlistTierStatusRunning WeightedWishlistTierStatus = "running"
	WeightedWishlistTierStatusDone    WeightedWishlistTierStatus = "done"
	WeightedWishlistTierStatusFailed  WeightedWishlistTierStatus = "failed"
)

// WeightedWishlistTier is the record of a weighted wishlist tier and its current status.
type WeightedWishlistTier struct {
	Code         string
	Label        string
	OwnerID      string
	Priority     int
	EndsAt       int
	Capacity     int
	Maximum      float64
	Unit         string
	LeadTimeDays int
	DiscountRate float64
	Timezone     string
	Status       WeightedWishlistTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedWishlistTier) IsTerminal() bool {
	switch w.Status {
	case WeightedWishlistTierStatusFailed:
		return true
	}
	return false
}

func (w *WeightedWishlistTier) CanMoveTo(next WeightedWishlistTierStatus) bool {
	switch w.Status {
	case WeightedWishlistTierStatusNew:
		return next == WeightedWishlistTierStatusFailed
	case WeightedWishlistTierStatusQueued:
		switch next {
		case WeightedWishlistTierStatusRunning, WeightedWishlistTierStatusDone:
			return true
		}
		return false
	case WeightedWishlistTierStatusRunning:
		switch next {
		case WeightedWishlistTierStatusDone:
			return true
		}
		return false
	case WeightedWishlistTierStatusDone:
		switch next {
		case WeightedWishlistTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedWishlistTier) MoveTo(next WeightedWishlistTierStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted wishlist tier %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedWishlistTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "weighted wishlist tier", w.Code)
}

func (w *WeightedWishlistTier) AdjustedExposure() float64 {
	return math.Round((float64(w.Capacity)+float64(w.LeadTimeDays))*100) / 100
}

func (w *WeightedWishlistTier) Copy() *WeightedWishlistTier {
	return &WeightedWishlistTier{
		Code:         w.Code,
		Label:        w.Label,
		OwnerID:      w.OwnerID,
		Priority:     w.Priority,
		EndsAt:       w.EndsAt,
		Capacity:     w.Capacity,
		Maximum:      w.Maximum,
		Unit:         w.Unit,
		LeadTimeDays: w.LeadTimeDays,
		DiscountRate: w.DiscountRate,
		Timezone:     w.Timezone,
		Status:       w.Status,
	}
}

func (w *WeightedWishlistTier) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWeightedWishlistTier starts a weighted wishlist tier in status new.
func NewWeightedWishlistTier(code string, label string) *WeightedWishlistTier {
	return &WeightedWishlistTier{
		Code:         code,
		Label:        label,
		OwnerID:      "",
		Priority:     0,
		EndsAt:       0,
		Capacity:     0,
		Maximum:      0.0,
		Unit:         "",
		LeadTimeDays: 0,
		DiscountRate: 0.0,
		Timezone:     "",
		Status:       WeightedWishlistTierStatusNew,
	}
}

// WeightedWishlistTierModifier is one step of the weighted wishlist tier calculation.
type WeightedWishlistTierModifier interface {
	Describe() string
	Adjust(item *WeightedWishlistTier, value float64) float64
}

type UnitWeightedWishlistTierAdjuster struct {
	Factors map[string]float64
}

var _ WeightedWishlistTierModifier = (*UnitWeightedWishlistTierAdjuster)(nil)

func (u *UnitWeightedWishlistTierAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitWeightedWishlistTierAdjuster) Adjust(item *WeightedWishlistTier, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentWeightedWishlistTierAdjuster struct {
	Percent float64
}

var _ WeightedWishlistTierModifier = (*PercentWeightedWishlistTierAdjuster)(nil)

func (p *PercentWeightedWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedWishlistTierAdjuster) Adjust(item *WeightedWishlistTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedWishlistTierAdjuster struct {
	Step float64
}

var _ WeightedWishlistTierModifier = (*RoundingWeightedWishlistTierAdjuster)(nil)

func (r *RoundingWeightedWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedWishlistTierAdjuster) Adjust(item *WeightedWishlistTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WeightedWishlistTierEngine runs the weighted wishlist tier steps in order and keeps a trace of each.
type WeightedWishlistTierEngine struct {
	Steps   []WeightedWishlistTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedWishlistTierEngine) Compute(item *WeightedWishlistTier) float64 {
	current := item.AdjustedExposure()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedWishlistTierEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedWishlistTierEngine) EvaluateAll(items []*WeightedWishlistTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedWishlistTierEngine() *WeightedWishlistTierEngine {
	return &WeightedWishlistTierEngine{
		Steps: []WeightedWishlistTierModifier{
			&UnitWeightedWishlistTierAdjuster{
				Factors: map[string]float64{"online": 1.0, "east": 0.86, "south": 0.97},
			},
			&PercentWeightedWishlistTierAdjuster{Percent: -2.7},
			&RoundingWeightedWishlistTierAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 57753.5,
	}
}

// WeightedWishlistTierView how screens and exports show a weighted wishlist tier.
type WeightedWishlistTierView struct {
	Code         string
	Label        string
	OwnerIDText  string
	Priority     string
	EndsAt       string
	Capacity     string
	Maximum      string
	UnitText     string
	LeadTimeDays string
	DiscountRate string
	Timezone     string
	StatusLabel  string
}

func ToWeightedWishlistTierView(item *WeightedWishlistTier) *WeightedWishlistTierView {
	return &WeightedWishlistTierView{
		Code:         item.Code,
		Label:        item.Label,
		OwnerIDText:  item.OwnerID,
		Priority:     strconv.Itoa(item.Priority),
		EndsAt:       strconv.Itoa(item.EndsAt),
		Capacity:     strconv.Itoa(item.Capacity),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		UnitText:     item.Unit,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Timezone:     item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedWishlistTierViews(items []*WeightedWishlistTier) []*WeightedWishlistTierView {
	views := []*WeightedWishlistTierView{}
	for _, item := range items {
		views = append(views, ToWeightedWishlistTierView(item))
	}
	return views
}

func SumWeightedWishlistTierView(view *WeightedWishlistTierView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedPriority) + float64(parsedEndsAt) + float64(parsedCapacity), nil
}

// WeightedWishlistTierReport totals of weighted wishlist tiers by unit.
type WeightedWishlistTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedWishlistTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedWishlistTierReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"unit", "count", "total", "share"})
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

func BuildWeightedWishlistTierReport(title string, items []*WeightedWishlistTier, clockValue clock.Clock) *WeightedWishlistTierReport {
	groups := collections.GroupBy(items, func(entry *WeightedWishlistTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedWishlistTier) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedWishlistTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyWeightedWishlistTier names the band a weighted wishlist tier score falls in.
func ClassifyWeightedWishlistTier(score float64) string {
	if score < 42.1 {
		return "high"
	}
	if score < 76.7 {
		return "medium"
	}
	if score < 91.4 {
		return "critical"
	}
	return "ok"
}

// WeightedWishlistTierBudgetFit counts how many amounts fit in a budget of 89566.0, in order.
func WeightedWishlistTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89566.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
