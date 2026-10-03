package estimate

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

// CappedMarkdownLedgerStatus where a capped markdown ledger is in its life cycle.
type CappedMarkdownLedgerStatus string

const (
	CappedMarkdownLedgerStatusDraft     CappedMarkdownLedgerStatus = "draft"
	CappedMarkdownLedgerStatusPending   CappedMarkdownLedgerStatus = "pending"
	CappedMarkdownLedgerStatusActive    CappedMarkdownLedgerStatus = "active"
	CappedMarkdownLedgerStatusSuspended CappedMarkdownLedgerStatus = "suspended"
	CappedMarkdownLedgerStatusClosed    CappedMarkdownLedgerStatus = "closed"
)

// CappedMarkdownLedger is a capped markdown ledger. Its code is unique within a tenant.
type CappedMarkdownLedger struct {
	Code        string
	Title       string
	Description string
	Channel     string
	Cost        float64
	Discount    float64
	Status      CappedMarkdownLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedMarkdownLedger) IsTerminal() bool {
	switch c.Status {
	case CappedMarkdownLedgerStatusClosed:
		return true
	}
	return false
}

func (c *CappedMarkdownLedger) CanMoveTo(next CappedMarkdownLedgerStatus) bool {
	switch c.Status {
	case CappedMarkdownLedgerStatusDraft:
		switch next {
		case CappedMarkdownLedgerStatusSuspended, CappedMarkdownLedgerStatusClosed:
			return true
		}
		return false
	case CappedMarkdownLedgerStatusPending:
		return next == CappedMarkdownLedgerStatusClosed
	case CappedMarkdownLedgerStatusActive:
		return next == CappedMarkdownLedgerStatusClosed
	case CappedMarkdownLedgerStatusSuspended:
		switch next {
		case CappedMarkdownLedgerStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedMarkdownLedger) MoveTo(next CappedMarkdownLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped markdown ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedMarkdownLedger) Label() string {
	return fmt.Sprintf("%v %v", "capped markdown ledger", c.Code)
}

func (c *CappedMarkdownLedger) NetExposure() float64 {
	return math.Round((c.Cost-c.Discount)*100) / 100
}

func (c *CappedMarkdownLedger) Copy() *CappedMarkdownLedger {
	return &CappedMarkdownLedger{
		Code:        c.Code,
		Title:       c.Title,
		Description: c.Description,
		Channel:     c.Channel,
		Cost:        c.Cost,
		Discount:    c.Discount,
		Status:      c.Status,
	}
}

func (c *CappedMarkdownLedger) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCappedMarkdownLedger starts a capped markdown ledger in status draft.
func NewCappedMarkdownLedger(code string, title string) *CappedMarkdownLedger {
	return &CappedMarkdownLedger{
		Code:        code,
		Title:       title,
		Description: "",
		Channel:     "",
		Cost:        0.0,
		Discount:    0.0,
		Status:      CappedMarkdownLedgerStatusDraft,
	}
}

// CappedMarkdownLedgerModifier is one step of the capped markdown ledger calculation.
type CappedMarkdownLedgerModifier interface {
	Describe() string
	Adjust(item *CappedMarkdownLedger, value float64) float64
}

type ChannelCappedMarkdownLedgerAdjuster struct {
	Factors map[string]float64
}

var _ CappedMarkdownLedgerModifier = (*ChannelCappedMarkdownLedgerAdjuster)(nil)

func (c *ChannelCappedMarkdownLedgerAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelCappedMarkdownLedgerAdjuster) Adjust(item *CappedMarkdownLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCappedMarkdownLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedMarkdownLedgerModifier = (*TieredCappedMarkdownLedgerAdjuster)(nil)

func (tcmla *TieredCappedMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcmla.Bounds))
}

func (tcmla *TieredCappedMarkdownLedgerAdjuster) Adjust(item *CappedMarkdownLedger, value float64) float64 {
	for index := range len(tcmla.Bounds) {
		if value <= tcmla.Bounds[index] && index < len(tcmla.Rates) {
			return value * tcmla.Rates[index]
		}
	}
	return value
}

type RoundingCappedMarkdownLedgerAdjuster struct {
	Step float64
}

var _ CappedMarkdownLedgerModifier = (*RoundingCappedMarkdownLedgerAdjuster)(nil)

func (r *RoundingCappedMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedMarkdownLedgerAdjuster) Adjust(item *CappedMarkdownLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CappedMarkdownLedgerCostOffsetAdjuster struct {
	Weight float64
}

var _ CappedMarkdownLedgerModifier = (*CappedMarkdownLedgerCostOffsetAdjuster)(nil)

func (c *CappedMarkdownLedgerCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", c.Weight)
}

func (c *CappedMarkdownLedgerCostOffsetAdjuster) Adjust(item *CappedMarkdownLedger, value float64) float64 {
	return value + item.Cost*c.Weight
}

// CappedMarkdownLedgerEngine runs the capped markdown ledger steps in order and keeps a trace of each.
type CappedMarkdownLedgerEngine struct {
	Steps   []CappedMarkdownLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedMarkdownLedgerEngine) Price(item *CappedMarkdownLedger) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedMarkdownLedgerEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedMarkdownLedgerEngine) EvaluateAll(items []*CappedMarkdownLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedMarkdownLedgerEngine() *CappedMarkdownLedgerEngine {
	return &CappedMarkdownLedgerEngine{
		Steps: []CappedMarkdownLedgerModifier{
			&ChannelCappedMarkdownLedgerAdjuster{Factors: map[string]float64{"online": 1.04, "north": 0.75}},
			&TieredCappedMarkdownLedgerAdjuster{
				Bounds: []float64{2418.0, 7933.0, 8073.0},
				Rates:  []float64{0.86, 0.87, 0.86},
			},
			&RoundingCappedMarkdownLedgerAdjuster{Step: 0.5},
			&CappedMarkdownLedgerCostOffsetAdjuster{Weight: 0.48},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 23385.8,
	}
}

// CappedMarkdownLedgerReport totals of capped markdown ledgers by channel.
type CappedMarkdownLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedMarkdownLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedMarkdownLedgerReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedMarkdownLedgerReport(title string, items []*CappedMarkdownLedger, clockValue clock.Clock) *CappedMarkdownLedgerReport {
	groups := collections.GroupBy(items, func(entry *CappedMarkdownLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedMarkdownLedger) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedMarkdownLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedMarkdownLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCappedMarkdownLedger names the band a capped markdown ledger score falls in.
func ClassifyCappedMarkdownLedger(score float64) string {
	if score < 24.9 {
		return "elevated"
	}
	if score < 33.7 {
		return "ok"
	}
	if score < 52.3 {
		return "medium"
	}
	if score < 61.3 {
		return "minimal"
	}
	return "high"
}

// ProbeCappedMarkdownLedger runs the default retry policy against a probe that succeeds late.
func ProbeCappedMarkdownLedger() int {
	policy := retry.DefaultPolicy("capped-markdown-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
