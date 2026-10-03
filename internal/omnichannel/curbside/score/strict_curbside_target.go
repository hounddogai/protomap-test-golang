package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictCurbsideTargetStatus where a strict curbside target is in its life cycle.
type StrictCurbsideTargetStatus string

const (
	StrictCurbsideTargetStatusDraft     StrictCurbsideTargetStatus = "draft"
	StrictCurbsideTargetStatusPending   StrictCurbsideTargetStatus = "pending"
	StrictCurbsideTargetStatusActive    StrictCurbsideTargetStatus = "active"
	StrictCurbsideTargetStatusSuspended StrictCurbsideTargetStatus = "suspended"
	StrictCurbsideTargetStatusClosed    StrictCurbsideTargetStatus = "closed"
)

// StrictCurbsideTarget is one strict curbside target, with what the planners need to act on it.
type StrictCurbsideTarget struct {
	Code      string
	Title     string
	ShelfCode string
	Name      string
	VendorID  string
	ListPrice float64
	Status    StrictCurbsideTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictCurbsideTarget) IsTerminal() bool {
	switch s.Status {
	case StrictCurbsideTargetStatusClosed:
		return true
	}
	return false
}

func (s *StrictCurbsideTarget) CanMoveTo(next StrictCurbsideTargetStatus) bool {
	switch s.Status {
	case StrictCurbsideTargetStatusDraft:
		return next == StrictCurbsideTargetStatusClosed
	case StrictCurbsideTargetStatusPending:
		return next == StrictCurbsideTargetStatusActive || next == StrictCurbsideTargetStatusClosed
	case StrictCurbsideTargetStatusActive:
		return next == StrictCurbsideTargetStatusClosed
	case StrictCurbsideTargetStatusSuspended:
		return next == StrictCurbsideTargetStatusClosed
	}
	return false
}

func (s *StrictCurbsideTarget) MoveTo(next StrictCurbsideTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict curbside target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictCurbsideTarget) Label() string {
	return fmt.Sprintf("%v %v", "strict curbside target", s.Code)
}

func (s *StrictCurbsideTarget) MeasuredValue() float64 {
	return s.ListPrice
}

func (s *StrictCurbsideTarget) Copy() *StrictCurbsideTarget {
	return &StrictCurbsideTarget{
		Code:      s.Code,
		Title:     s.Title,
		ShelfCode: s.ShelfCode,
		Name:      s.Name,
		VendorID:  s.VendorID,
		ListPrice: s.ListPrice,
		Status:    s.Status,
	}
}

func (s *StrictCurbsideTarget) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictCurbsideTarget starts a strict curbside target in status draft.
func NewStrictCurbsideTarget(code string, title string) *StrictCurbsideTarget {
	return &StrictCurbsideTarget{
		Code:      code,
		Title:     title,
		ShelfCode: "",
		Name:      "",
		VendorID:  "",
		ListPrice: 0.0,
		Status:    StrictCurbsideTargetStatusDraft,
	}
}

// StrictCurbsideTargetAdjuster is one step of the strict curbside target calculation.
type StrictCurbsideTargetAdjuster interface {
	Describe() string
	Adjust(item *StrictCurbsideTarget, value float64) float64
}

type TitleStrictCurbsideTargetAdjuster struct {
	Factors map[string]float64
}

var _ StrictCurbsideTargetAdjuster = (*TitleStrictCurbsideTargetAdjuster)(nil)

func (tscta *TitleStrictCurbsideTargetAdjuster) Describe() string {
	return "by title"
}

func (tscta *TitleStrictCurbsideTargetAdjuster) Adjust(item *StrictCurbsideTarget, value float64) float64 {
	factor, ok := tscta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentStrictCurbsideTargetAdjuster struct {
	Percent float64
}

var _ StrictCurbsideTargetAdjuster = (*PercentStrictCurbsideTargetAdjuster)(nil)

func (p *PercentStrictCurbsideTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictCurbsideTargetAdjuster) Adjust(item *StrictCurbsideTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingStrictCurbsideTargetAdjuster struct {
	Step float64
}

var _ StrictCurbsideTargetAdjuster = (*RoundingStrictCurbsideTargetAdjuster)(nil)

func (r *RoundingStrictCurbsideTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictCurbsideTargetAdjuster) Adjust(item *StrictCurbsideTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedStrictCurbsideTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictCurbsideTargetAdjuster = (*FlaggedStrictCurbsideTargetAdjuster)(nil)

func (f *FlaggedStrictCurbsideTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictCurbsideTargetAdjuster) Adjust(item *StrictCurbsideTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredStrictCurbsideTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictCurbsideTargetAdjuster = (*TieredStrictCurbsideTargetAdjuster)(nil)

func (tscta *TieredStrictCurbsideTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tscta.Bounds))
}

func (tscta *TieredStrictCurbsideTargetAdjuster) Adjust(item *StrictCurbsideTarget, value float64) float64 {
	for index := range len(tscta.Bounds) {
		if value <= tscta.Bounds[index] && index < len(tscta.Rates) {
			return value * tscta.Rates[index]
		}
	}
	return value
}

type CapStrictCurbsideTargetAdjuster struct {
	Cap float64
}

var _ StrictCurbsideTargetAdjuster = (*CapStrictCurbsideTargetAdjuster)(nil)

func (c *CapStrictCurbsideTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictCurbsideTargetAdjuster) Adjust(item *StrictCurbsideTarget, value float64) float64 {
	return min(value, c.Cap)
}

// StrictCurbsideTargetEngine runs the strict curbside target steps in order and keeps a trace of each.
type StrictCurbsideTargetEngine struct {
	Steps   []StrictCurbsideTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictCurbsideTargetEngine) Price(item *StrictCurbsideTarget) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictCurbsideTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictCurbsideTargetEngine) EvaluateAll(items []*StrictCurbsideTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStrictCurbsideTargetEngine(flagsValue *flags.Registry) *StrictCurbsideTargetEngine {
	return &StrictCurbsideTargetEngine{
		Steps: []StrictCurbsideTargetAdjuster{
			&TitleStrictCurbsideTargetAdjuster{
				Factors: map[string]float64{"west": 1.18, "central": 1.36, "south": 1.28},
			},
			&PercentStrictCurbsideTargetAdjuster{Percent: -9.9},
			&RoundingStrictCurbsideTargetAdjuster{Step: 0.05},
			&FlaggedStrictCurbsideTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-curbside-target-manual",
				Percent: 9.3,
			},
			&TieredStrictCurbsideTargetAdjuster{Bounds: []float64{760.0, 8583.0}, Rates: []float64{0.81, 1.17}},
			&CapStrictCurbsideTargetAdjuster{Cap: 43222.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 83501.0,
	}
}

// StrictCurbsideTargetReport totals of strict curbside targets by title.
type StrictCurbsideTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictCurbsideTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictCurbsideTargetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictCurbsideTargetReport(title string, items []*StrictCurbsideTarget, clockValue clock.Clock) *StrictCurbsideTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &StrictCurbsideTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeStrictCurbsideTarget runs the default retry policy against a probe that succeeds late.
func ProbeStrictCurbsideTarget() int {
	policy := retry.DefaultPolicy("strict-curbside-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictCurbsideTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// StrictCurbsideTargetBudgetFit counts how many amounts fit in a budget of 48035.0, in order.
func StrictCurbsideTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48035.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
