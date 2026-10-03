package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotClaimStatus where a pickup slot claim is in its life cycle.
type PickupSlotClaimStatus string

const (
	PickupSlotClaimStatusCreated   PickupSlotClaimStatus = "created"
	PickupSlotClaimStatusValidated PickupSlotClaimStatus = "validated"
	PickupSlotClaimStatusPublished PickupSlotClaimStatus = "published"
	PickupSlotClaimStatusRetired   PickupSlotClaimStatus = "retired"
)

// PickupSlotClaim is a pickup slot claim. Its code is unique within a tenant.
type PickupSlotClaim struct {
	Code            string
	Name            string
	DurationMinutes int
	Weight          float64
	Active          bool
	Amount          float64
	Ceiling         float64
	Margin          float64
	Region          string
	Status          PickupSlotClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotClaim) IsTerminal() bool {
	switch p.Status {
	case PickupSlotClaimStatusRetired:
		return true
	}
	return false
}

func (p *PickupSlotClaim) CanMoveTo(next PickupSlotClaimStatus) bool {
	switch p.Status {
	case PickupSlotClaimStatusCreated:
		return next == PickupSlotClaimStatusValidated || next == PickupSlotClaimStatusPublished
	case PickupSlotClaimStatusValidated:
		switch next {
		case PickupSlotClaimStatusPublished, PickupSlotClaimStatusRetired:
			return true
		}
		return false
	case PickupSlotClaimStatusPublished:
		return next == PickupSlotClaimStatusRetired
	}
	return false
}

func (p *PickupSlotClaim) MoveTo(next PickupSlotClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotClaim) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot claim", p.Code)
}

func (p *PickupSlotClaim) NetLoad() float64 {
	return math.Round((float64(p.DurationMinutes)-p.Margin)*100) / 100
}

func (p *PickupSlotClaim) Copy() *PickupSlotClaim {
	return &PickupSlotClaim{
		Code:            p.Code,
		Name:            p.Name,
		DurationMinutes: p.DurationMinutes,
		Weight:          p.Weight,
		Active:          p.Active,
		Amount:          p.Amount,
		Ceiling:         p.Ceiling,
		Margin:          p.Margin,
		Region:          p.Region,
		Status:          p.Status,
	}
}

func (p *PickupSlotClaim) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPickupSlotClaim starts a pickup slot claim in status created.
func NewPickupSlotClaim(code string, name string) *PickupSlotClaim {
	return &PickupSlotClaim{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Weight:          0.0,
		Active:          false,
		Amount:          0.0,
		Ceiling:         0.0,
		Margin:          0.0,
		Region:          "",
		Status:          PickupSlotClaimStatusCreated,
	}
}

// PickupSlotClaimModifier is one step of the pickup slot claim calculation.
type PickupSlotClaimModifier interface {
	Describe() string
	Adjust(item *PickupSlotClaim, value float64) float64
}

type PercentPickupSlotClaimAdjuster struct {
	Percent float64
}

var _ PickupSlotClaimModifier = (*PercentPickupSlotClaimAdjuster)(nil)

func (p *PercentPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotClaimAdjuster) Adjust(item *PickupSlotClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPickupSlotClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotClaimModifier = (*TieredPickupSlotClaimAdjuster)(nil)

func (tpsca *TieredPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsca.Bounds))
}

func (tpsca *TieredPickupSlotClaimAdjuster) Adjust(item *PickupSlotClaim, value float64) float64 {
	for index := range len(tpsca.Bounds) {
		if value <= tpsca.Bounds[index] && index < len(tpsca.Rates) {
			return value * tpsca.Rates[index]
		}
	}
	return value
}

type RoundingPickupSlotClaimAdjuster struct {
	Step float64
}

var _ PickupSlotClaimModifier = (*RoundingPickupSlotClaimAdjuster)(nil)

func (r *RoundingPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotClaimAdjuster) Adjust(item *PickupSlotClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PickupSlotClaimEngine runs the pickup slot claim steps in order and keeps a trace of each.
type PickupSlotClaimEngine struct {
	Steps   []PickupSlotClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotClaimEngine) Run(item *PickupSlotClaim) float64 {
	current := item.NetLoad()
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

func (p *PickupSlotClaimEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotClaimEngine) EvaluateAll(items []*PickupSlotClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPickupSlotClaimEngine() *PickupSlotClaimEngine {
	return &PickupSlotClaimEngine{
		Steps: []PickupSlotClaimModifier{
			&PercentPickupSlotClaimAdjuster{Percent: 22.4},
			&TieredPickupSlotClaimAdjuster{
				Bounds: []float64{3146.0, 5916.0, 7620.0},
				Rates:  []float64{0.87, 0.82, 0.84},
			},
			&RoundingPickupSlotClaimAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 51849.8,
	}
}

// PickupSlotClaimView how screens and exports show a pickup slot claim.
type PickupSlotClaimView struct {
	Code                string
	Name                string
	DurationMinutesText string
	Weight              string
	Active              string
	Amount              string
	Ceiling             string
	MarginText          string
	Region              string
	StatusLabel         string
}

func ToPickupSlotClaimView(item *PickupSlotClaim) *PickupSlotClaimView {
	return &PickupSlotClaimView{
		Code:                item.Code,
		Name:                item.Name,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Weight:              strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Active:              fmt.Sprintf("%v", item.Active),
		Amount:              strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Ceiling:             strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		MarginText:          strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Region:              item.Region,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotClaimViews(items []*PickupSlotClaim) []*PickupSlotClaimView {
	views := []*PickupSlotClaimView{}
	for _, item := range items {
		views = append(views, ToPickupSlotClaimView(item))
	}
	return views
}

func SumPickupSlotClaimView(view *PickupSlotClaimView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedWeight + parsedAmount, nil
}

// PickupSlotClaimReport totals of pickup slot claims by region.
type PickupSlotClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotClaimReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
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

func BuildPickupSlotClaimReport(title string, items []*PickupSlotClaim, clockValue clock.Clock) *PickupSlotClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &PickupSlotClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PickupSlotClaimBudgetFit counts how many amounts fit in a budget of 82770.0, in order.
func PickupSlotClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82770.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePickupSlotClaim runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotClaim() int {
	policy := retry.DefaultPolicy("pickup-slot-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PickupSlotClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func PickupSlotClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
