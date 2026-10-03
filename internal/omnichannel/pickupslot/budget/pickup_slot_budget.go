// Package budget holds the pickup slot budget records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package budget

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

// PickupSlotBudgetStatus where a pickup slot budget is in its life cycle.
type PickupSlotBudgetStatus string

const (
	PickupSlotBudgetStatusPlanned    PickupSlotBudgetStatus = "planned"
	PickupSlotBudgetStatusScheduled  PickupSlotBudgetStatus = "scheduled"
	PickupSlotBudgetStatusInProgress PickupSlotBudgetStatus = "in_progress"
	PickupSlotBudgetStatusCompleted  PickupSlotBudgetStatus = "completed"
	PickupSlotBudgetStatusCancelled  PickupSlotBudgetStatus = "cancelled"
)

// PickupSlotBudget is one pickup slot budget, with what the planners need to act on it.
type PickupSlotBudget struct {
	Code       string
	Label      string
	UnitPrice  float64
	SKU        string
	BasketSize int
	WindowDays int
	EndsAt     int
	MarginRate float64
	Status     PickupSlotBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotBudget) IsTerminal() bool {
	switch p.Status {
	case PickupSlotBudgetStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotBudget) CanMoveTo(next PickupSlotBudgetStatus) bool {
	switch p.Status {
	case PickupSlotBudgetStatusPlanned:
		switch next {
		case PickupSlotBudgetStatusScheduled, PickupSlotBudgetStatusCancelled:
			return true
		}
		return false
	case PickupSlotBudgetStatusScheduled:
		switch next {
		case PickupSlotBudgetStatusCancelled:
			return true
		}
		return false
	case PickupSlotBudgetStatusInProgress:
		switch next {
		case PickupSlotBudgetStatusCompleted, PickupSlotBudgetStatusCancelled:
			return true
		}
		return false
	case PickupSlotBudgetStatusCompleted:
		switch next {
		case PickupSlotBudgetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotBudget) MoveTo(next PickupSlotBudgetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot budget %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotBudget) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PickupSlotBudget) WeightedLoad() float64 {
	return math.Round((p.MarginRate+float64(p.WindowDays))*100) / 100
}

func (p *PickupSlotBudget) Copy() *PickupSlotBudget {
	return &PickupSlotBudget{
		Code:       p.Code,
		Label:      p.Label,
		UnitPrice:  p.UnitPrice,
		SKU:        p.SKU,
		BasketSize: p.BasketSize,
		WindowDays: p.WindowDays,
		EndsAt:     p.EndsAt,
		MarginRate: p.MarginRate,
		Status:     p.Status,
	}
}

func (p *PickupSlotBudget) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPickupSlotBudget starts a pickup slot budget in status planned.
func NewPickupSlotBudget(code string, label string) *PickupSlotBudget {
	return &PickupSlotBudget{
		Code:       code,
		Label:      label,
		UnitPrice:  0.0,
		SKU:        "",
		BasketSize: 0,
		WindowDays: 0,
		EndsAt:     0,
		MarginRate: 0.0,
		Status:     PickupSlotBudgetStatusPlanned,
	}
}

// PickupSlotBudgetFactor is one step of the pickup slot budget calculation.
type PickupSlotBudgetFactor interface {
	Describe() string
	Adjust(item *PickupSlotBudget, value float64) float64
}

type TieredPickupSlotBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotBudgetFactor = (*TieredPickupSlotBudgetAdjuster)(nil)

func (tpsba *TieredPickupSlotBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsba.Bounds))
}

func (tpsba *TieredPickupSlotBudgetAdjuster) Adjust(item *PickupSlotBudget, value float64) float64 {
	for index := range len(tpsba.Bounds) {
		if value <= tpsba.Bounds[index] && index < len(tpsba.Rates) {
			return value * tpsba.Rates[index]
		}
	}
	return value
}

type PercentPickupSlotBudgetAdjuster struct {
	Percent float64
}

var _ PickupSlotBudgetFactor = (*PercentPickupSlotBudgetAdjuster)(nil)

func (p *PercentPickupSlotBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotBudgetAdjuster) Adjust(item *PickupSlotBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelPickupSlotBudgetAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotBudgetFactor = (*LabelPickupSlotBudgetAdjuster)(nil)

func (l *LabelPickupSlotBudgetAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPickupSlotBudgetAdjuster) Adjust(item *PickupSlotBudget, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPickupSlotBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotBudgetFactor = (*FlaggedPickupSlotBudgetAdjuster)(nil)

func (f *FlaggedPickupSlotBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotBudgetAdjuster) Adjust(item *PickupSlotBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PickupSlotBudgetUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotBudgetFactor = (*PickupSlotBudgetUnitPriceOffsetAdjuster)(nil)

func (p *PickupSlotBudgetUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", p.Weight)
}

func (p *PickupSlotBudgetUnitPriceOffsetAdjuster) Adjust(item *PickupSlotBudget, value float64) float64 {
	return value + item.UnitPrice*p.Weight
}

type RoundingPickupSlotBudgetAdjuster struct {
	Step float64
}

var _ PickupSlotBudgetFactor = (*RoundingPickupSlotBudgetAdjuster)(nil)

func (r *RoundingPickupSlotBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotBudgetAdjuster) Adjust(item *PickupSlotBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PickupSlotBudgetEngine runs the pickup slot budget steps in order and keeps a trace of each.
type PickupSlotBudgetEngine struct {
	Steps   []PickupSlotBudgetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotBudgetEngine) Price(item *PickupSlotBudget) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PickupSlotBudgetEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotBudgetEngine) EvaluateAll(items []*PickupSlotBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPickupSlotBudgetEngine(flagsValue *flags.Registry) *PickupSlotBudgetEngine {
	return &PickupSlotBudgetEngine{
		Steps: []PickupSlotBudgetFactor{
			&TieredPickupSlotBudgetAdjuster{Bounds: []float64{3036.0, 9085.0}, Rates: []float64{0.8, 1.14}},
			&PercentPickupSlotBudgetAdjuster{Percent: 11.9},
			&LabelPickupSlotBudgetAdjuster{
				Factors: map[string]float64{"south": 0.84, "west": 1.16, "online": 1.16},
			},
			&FlaggedPickupSlotBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "pickup-slot-budget-tiered",
				Percent: -3.8,
			},
			&PickupSlotBudgetUnitPriceOffsetAdjuster{Weight: 0.53},
			&RoundingPickupSlotBudgetAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 36484.7,
	}
}

// PickupSlotBudgetReport totals of pickup slot budgets by label.
type PickupSlotBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotBudgetReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotBudgetReport(title string, items []*PickupSlotBudget, clockValue clock.Clock) *PickupSlotBudgetReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotBudget) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergePickupSlotBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePickupSlotBudgetCode puts a pickup slot budget code in its canonical PSB- form.
func NormalizePickupSlotBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSB-") {
		return clean
	}
	return fmt.Sprintf("PSB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PickupSlotBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func PickupSlotBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
