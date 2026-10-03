package rule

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

// EndlessAisleMilestoneStatus where a endless aisle milestone is in its life cycle.
type EndlessAisleMilestoneStatus string

const (
	EndlessAisleMilestoneStatusCreated   EndlessAisleMilestoneStatus = "created"
	EndlessAisleMilestoneStatusValidated EndlessAisleMilestoneStatus = "validated"
	EndlessAisleMilestoneStatusPublished EndlessAisleMilestoneStatus = "published"
	EndlessAisleMilestoneStatusRetired   EndlessAisleMilestoneStatus = "retired"
)

// EndlessAisleMilestone is the record of a endless aisle milestone and its current status.
type EndlessAisleMilestone struct {
	Code        string
	Name        string
	ListPrice   float64
	Description string
	Ceiling     float64
	BatchSize   int
	Status      EndlessAisleMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleMilestone) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleMilestoneStatusRetired:
		return true
	}
	return false
}

func (e *EndlessAisleMilestone) CanMoveTo(next EndlessAisleMilestoneStatus) bool {
	switch e.Status {
	case EndlessAisleMilestoneStatusCreated:
		return next == EndlessAisleMilestoneStatusPublished || next == EndlessAisleMilestoneStatusRetired
	case EndlessAisleMilestoneStatusValidated:
		switch next {
		case EndlessAisleMilestoneStatusRetired:
			return true
		}
		return false
	case EndlessAisleMilestoneStatusPublished:
		return next == EndlessAisleMilestoneStatusRetired
	}
	return false
}

func (e *EndlessAisleMilestone) MoveTo(next EndlessAisleMilestoneStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle milestone %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleMilestone) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Name)
}

func (e *EndlessAisleMilestone) AdjustedTotal() float64 {
	return math.Round((float64(e.BatchSize)-e.Ceiling)*100) / 100
}

func (e *EndlessAisleMilestone) Copy() *EndlessAisleMilestone {
	return &EndlessAisleMilestone{
		Code:        e.Code,
		Name:        e.Name,
		ListPrice:   e.ListPrice,
		Description: e.Description,
		Ceiling:     e.Ceiling,
		BatchSize:   e.BatchSize,
		Status:      e.Status,
	}
}

func (e *EndlessAisleMilestone) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleMilestone starts a endless aisle milestone in status created.
func NewEndlessAisleMilestone(code string, name string) *EndlessAisleMilestone {
	return &EndlessAisleMilestone{
		Code:        code,
		Name:        name,
		ListPrice:   0.0,
		Description: "",
		Ceiling:     0.0,
		BatchSize:   0,
		Status:      EndlessAisleMilestoneStatusCreated,
	}
}

// EndlessAisleMilestoneModifier is one step of the endless aisle milestone calculation.
type EndlessAisleMilestoneModifier interface {
	Describe() string
	Adjust(item *EndlessAisleMilestone, value float64) float64
}

type TieredEndlessAisleMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleMilestoneModifier = (*TieredEndlessAisleMilestoneAdjuster)(nil)

func (teama *TieredEndlessAisleMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teama.Bounds))
}

func (teama *TieredEndlessAisleMilestoneAdjuster) Adjust(item *EndlessAisleMilestone, value float64) float64 {
	for index := range len(teama.Bounds) {
		if value <= teama.Bounds[index] && index < len(teama.Rates) {
			return value * teama.Rates[index]
		}
	}
	return value
}

type MinimumEndlessAisleMilestoneAdjuster struct {
	Minimum float64
}

var _ EndlessAisleMilestoneModifier = (*MinimumEndlessAisleMilestoneAdjuster)(nil)

func (m *MinimumEndlessAisleMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleMilestoneAdjuster) Adjust(item *EndlessAisleMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentEndlessAisleMilestoneAdjuster struct {
	Percent float64
}

var _ EndlessAisleMilestoneModifier = (*PercentEndlessAisleMilestoneAdjuster)(nil)

func (p *PercentEndlessAisleMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleMilestoneAdjuster) Adjust(item *EndlessAisleMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingEndlessAisleMilestoneAdjuster struct {
	Step float64
}

var _ EndlessAisleMilestoneModifier = (*RoundingEndlessAisleMilestoneAdjuster)(nil)

func (r *RoundingEndlessAisleMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleMilestoneAdjuster) Adjust(item *EndlessAisleMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type EndlessAisleMilestoneBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleMilestoneModifier = (*EndlessAisleMilestoneBatchSizeOffsetAdjuster)(nil)

func (e *EndlessAisleMilestoneBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", e.Weight)
}

func (e *EndlessAisleMilestoneBatchSizeOffsetAdjuster) Adjust(item *EndlessAisleMilestone, value float64) float64 {
	return value + float64(item.BatchSize)*e.Weight
}

type NameEndlessAisleMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleMilestoneModifier = (*NameEndlessAisleMilestoneAdjuster)(nil)

func (n *NameEndlessAisleMilestoneAdjuster) Describe() string {
	return "by name"
}

func (n *NameEndlessAisleMilestoneAdjuster) Adjust(item *EndlessAisleMilestone, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// EndlessAisleMilestoneEngine runs the endless aisle milestone steps in order and keeps a trace of each.
type EndlessAisleMilestoneEngine struct {
	Steps   []EndlessAisleMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleMilestoneEngine) Price(item *EndlessAisleMilestone) float64 {
	current := item.AdjustedTotal()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleMilestoneEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleMilestoneEngine) EvaluateAll(items []*EndlessAisleMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultEndlessAisleMilestoneEngine() *EndlessAisleMilestoneEngine {
	return &EndlessAisleMilestoneEngine{
		Steps: []EndlessAisleMilestoneModifier{
			&TieredEndlessAisleMilestoneAdjuster{
				Bounds: []float64{4116.0, 6668.0, 8921.0},
				Rates:  []float64{1.01, 0.84, 1.12},
			},
			&MinimumEndlessAisleMilestoneAdjuster{Minimum: 4.8},
			&PercentEndlessAisleMilestoneAdjuster{Percent: 0.1},
			&RoundingEndlessAisleMilestoneAdjuster{Step: 5.0},
			&EndlessAisleMilestoneBatchSizeOffsetAdjuster{Weight: 1.41},
			&NameEndlessAisleMilestoneAdjuster{Factors: map[string]float64{"west": 0.93}},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 24562.9,
	}
}

// EndlessAisleMilestoneReport totals of endless aisle milestones by name.
type EndlessAisleMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleMilestoneReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleMilestoneReport(title string, items []*EndlessAisleMilestone, clockValue clock.Clock) *EndlessAisleMilestoneReport {
	groups := collections.GroupBy(items, func(entry *EndlessAisleMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *EndlessAisleMilestone) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &EndlessAisleMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func EndlessAisleMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// EndlessAisleMilestoneBudgetFit counts how many amounts fit in a budget of 27042.0, in order.
func EndlessAisleMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27042.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func EndlessAisleMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
