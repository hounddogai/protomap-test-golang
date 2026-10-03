package laddersnapshot

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderOverrideStatus where a price ladder override is in its life cycle.
type PriceLadderOverrideStatus string

const (
	PriceLadderOverrideStatusPlanned    PriceLadderOverrideStatus = "planned"
	PriceLadderOverrideStatusScheduled  PriceLadderOverrideStatus = "scheduled"
	PriceLadderOverrideStatusInProgress PriceLadderOverrideStatus = "in_progress"
	PriceLadderOverrideStatusCompleted  PriceLadderOverrideStatus = "completed"
	PriceLadderOverrideStatusCancelled  PriceLadderOverrideStatus = "cancelled"
)

// PriceLadderOverride is a price ladder override as the price ladder team keeps it.
type PriceLadderOverride struct {
	Code         string
	Label        string
	VendorID     string
	StartsAt     int
	Discount     float64
	Priority     int
	Ceiling      float64
	Rate         float64
	LeadTimeDays int
	Cost         float64
	PromoCode    string
	Status       PriceLadderOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderOverride) IsTerminal() bool {
	switch p.Status {
	case PriceLadderOverrideStatusCancelled:
		return true
	}
	return false
}

func (p *PriceLadderOverride) CanMoveTo(next PriceLadderOverrideStatus) bool {
	switch p.Status {
	case PriceLadderOverrideStatusPlanned:
		switch next {
		case PriceLadderOverrideStatusScheduled, PriceLadderOverrideStatusInProgress:
			return true
		}
		return false
	case PriceLadderOverrideStatusScheduled:
		return next == PriceLadderOverrideStatusInProgress || next == PriceLadderOverrideStatusCancelled
	case PriceLadderOverrideStatusInProgress:
		return next == PriceLadderOverrideStatusCancelled
	case PriceLadderOverrideStatusCompleted:
		return next == PriceLadderOverrideStatusCancelled
	}
	return false
}

func (p *PriceLadderOverride) MoveTo(next PriceLadderOverrideStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder override %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderOverride) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PriceLadderOverride) AdjustedTotal() float64 {
	return math.Round((float64(p.StartsAt)-p.Discount)*100) / 100
}

func (p *PriceLadderOverride) Copy() *PriceLadderOverride {
	return &PriceLadderOverride{
		Code:         p.Code,
		Label:        p.Label,
		VendorID:     p.VendorID,
		StartsAt:     p.StartsAt,
		Discount:     p.Discount,
		Priority:     p.Priority,
		Ceiling:      p.Ceiling,
		Rate:         p.Rate,
		LeadTimeDays: p.LeadTimeDays,
		Cost:         p.Cost,
		PromoCode:    p.PromoCode,
		Status:       p.Status,
	}
}

func (p *PriceLadderOverride) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceLadderOverride starts a price ladder override in status planned.
func NewPriceLadderOverride(code string, label string) *PriceLadderOverride {
	return &PriceLadderOverride{
		Code:         code,
		Label:        label,
		VendorID:     "",
		StartsAt:     0,
		Discount:     0.0,
		Priority:     0,
		Ceiling:      0.0,
		Rate:         0.0,
		LeadTimeDays: 0,
		Cost:         0.0,
		PromoCode:    "",
		Status:       PriceLadderOverrideStatusPlanned,
	}
}

// PriceLadderOverrideReport totals of price ladder overrides by label.
type PriceLadderOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderOverrideReport) Render() string {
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

func BuildPriceLadderOverrideReport(title string, items []*PriceLadderOverride, clockValue clock.Clock) *PriceLadderOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &PriceLadderOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PriceLadderOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PriceLadderOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePriceLadderOverride runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderOverride() int {
	policy := retry.DefaultPolicy("price-ladder-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePriceLadderOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
