package ledger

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

// PriceZoneCycleStatus where a price zone cycle is in its life cycle.
type PriceZoneCycleStatus string

const (
	PriceZoneCycleStatusIdle     PriceZoneCycleStatus = "idle"
	PriceZoneCycleStatusWarming  PriceZoneCycleStatus = "warming"
	PriceZoneCycleStatusReady    PriceZoneCycleStatus = "ready"
	PriceZoneCycleStatusDraining PriceZoneCycleStatus = "draining"
	PriceZoneCycleStatusStopped  PriceZoneCycleStatus = "stopped"
)

// PriceZoneCycle is one price zone cycle, with what the planners need to act on it.
type PriceZoneCycle struct {
	Code       string
	Name       string
	MarginRate float64
	Source     string
	Summary    string
	GraceDays  int
	Tags       []string
	Reviewer   string
	Status     PriceZoneCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneCycle) IsTerminal() bool {
	switch p.Status {
	case PriceZoneCycleStatusStopped:
		return true
	}
	return false
}

func (p *PriceZoneCycle) CanMoveTo(next PriceZoneCycleStatus) bool {
	switch p.Status {
	case PriceZoneCycleStatusIdle:
		return next == PriceZoneCycleStatusWarming
	case PriceZoneCycleStatusWarming:
		return next == PriceZoneCycleStatusReady || next == PriceZoneCycleStatusDraining
	case PriceZoneCycleStatusReady:
		switch next {
		case PriceZoneCycleStatusDraining, PriceZoneCycleStatusStopped:
			return true
		}
		return false
	case PriceZoneCycleStatusDraining:
		switch next {
		case PriceZoneCycleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneCycle) MoveTo(next PriceZoneCycleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone cycle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneCycle) Label() string {
	return fmt.Sprintf("%v %v", "price zone cycle", p.Code)
}

func (p *PriceZoneCycle) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceZoneCycle) WeightedTotal() float64 {
	return math.Round((p.MarginRate-float64(p.GraceDays))*100) / 100
}

func (p *PriceZoneCycle) Copy() *PriceZoneCycle {
	return &PriceZoneCycle{
		Code:       p.Code,
		Name:       p.Name,
		MarginRate: p.MarginRate,
		Source:     p.Source,
		Summary:    p.Summary,
		GraceDays:  p.GraceDays,
		Tags:       p.Tags,
		Reviewer:   p.Reviewer,
		Status:     p.Status,
	}
}

func (p *PriceZoneCycle) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPriceZoneCycle starts a price zone cycle in status idle.
func NewPriceZoneCycle(code string, name string) *PriceZoneCycle {
	return &PriceZoneCycle{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		Source:     "",
		Summary:    "",
		GraceDays:  0,
		Tags:       []string{},
		Reviewer:   "",
		Status:     PriceZoneCycleStatusIdle,
	}
}

// PriceZoneCycleView how screens and exports show a price zone cycle.
type PriceZoneCycleView struct {
	CodeText    string
	NameText    string
	MarginRate  string
	Source      string
	SummaryText string
	GraceDays   string
	Reviewer    string
	StatusLabel string
}

func ToPriceZoneCycleView(item *PriceZoneCycle) *PriceZoneCycleView {
	return &PriceZoneCycleView{
		CodeText:    item.Code,
		NameText:    item.Name,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Source:      item.Source,
		SummaryText: text.Truncate(item.Summary, 40),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Reviewer:    text.Truncate(item.Reviewer, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneCycleViews(items []*PriceZoneCycle) []*PriceZoneCycleView {
	views := []*PriceZoneCycleView{}
	for _, item := range items {
		views = append(views, ToPriceZoneCycleView(item))
	}
	return views
}

func SumPriceZoneCycleView(view *PriceZoneCycleView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMarginRate + float64(parsedGraceDays), nil
}

// PriceZoneCycleReport totals of price zone cycles by source.
type PriceZoneCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneCycleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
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

func BuildPriceZoneCycleReport(title string, items []*PriceZoneCycle, clockValue clock.Clock) *PriceZoneCycleReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneCycle) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbePriceZoneCycle runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneCycle() int {
	policy := retry.DefaultPolicy("price-zone-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceZoneCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
