// Package delistingtier holds the scheduled delisting tier records of assortment's delisting work, and the
// rules, stores, and calculations around them.
package delistingtier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledDelistingTierStatus where a scheduled delisting tier is in its life cycle.
type ScheduledDelistingTierStatus string

const (
	ScheduledDelistingTierStatusRequested ScheduledDelistingTierStatus = "requested"
	ScheduledDelistingTierStatusGranted   ScheduledDelistingTierStatus = "granted"
	ScheduledDelistingTierStatusRevoked   ScheduledDelistingTierStatus = "revoked"
	ScheduledDelistingTierStatusExpired   ScheduledDelistingTierStatus = "expired"
)

// ScheduledDelistingTier is the record of a scheduled delisting tier and its current status.
type ScheduledDelistingTier struct {
	Code       string
	Title      string
	Summary    string
	Visible    bool
	BasketSize int
	Quantity   int
	Pinned     bool
	Minimum    float64
	FloorValue float64
	Weight     float64
	Archived   bool
	Status     ScheduledDelistingTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledDelistingTier) IsTerminal() bool {
	switch s.Status {
	case ScheduledDelistingTierStatusExpired:
		return true
	}
	return false
}

func (s *ScheduledDelistingTier) CanMoveTo(next ScheduledDelistingTierStatus) bool {
	switch s.Status {
	case ScheduledDelistingTierStatusRequested:
		switch next {
		case ScheduledDelistingTierStatusGranted, ScheduledDelistingTierStatusRevoked:
			return true
		}
		return false
	case ScheduledDelistingTierStatusGranted:
		switch next {
		case ScheduledDelistingTierStatusExpired:
			return true
		}
		return false
	case ScheduledDelistingTierStatusRevoked:
		return next == ScheduledDelistingTierStatusExpired
	}
	return false
}

func (s *ScheduledDelistingTier) MoveTo(next ScheduledDelistingTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled delisting tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledDelistingTier) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ScheduledDelistingTier) EffectiveValue() float64 {
	return math.Round((s.FloorValue-s.Weight)*100) / 100
}

func (s *ScheduledDelistingTier) Copy() *ScheduledDelistingTier {
	return &ScheduledDelistingTier{
		Code:       s.Code,
		Title:      s.Title,
		Summary:    s.Summary,
		Visible:    s.Visible,
		BasketSize: s.BasketSize,
		Quantity:   s.Quantity,
		Pinned:     s.Pinned,
		Minimum:    s.Minimum,
		FloorValue: s.FloorValue,
		Weight:     s.Weight,
		Archived:   s.Archived,
		Status:     s.Status,
	}
}

func (s *ScheduledDelistingTier) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledDelistingTier starts a scheduled delisting tier in status requested.
func NewScheduledDelistingTier(code string, title string) *ScheduledDelistingTier {
	return &ScheduledDelistingTier{
		Code:       code,
		Title:      title,
		Summary:    "",
		Visible:    false,
		BasketSize: 0,
		Quantity:   0,
		Pinned:     false,
		Minimum:    0.0,
		FloorValue: 0.0,
		Weight:     0.0,
		Archived:   false,
		Status:     ScheduledDelistingTierStatusRequested,
	}
}

// ScheduledDelistingTierStep is one step of the scheduled delisting tier calculation.
type ScheduledDelistingTierStep interface {
	Describe() string
	Adjust(item *ScheduledDelistingTier, value float64) float64
}

type PercentScheduledDelistingTierAdjuster struct {
	Percent float64
}

var _ ScheduledDelistingTierStep = (*PercentScheduledDelistingTierAdjuster)(nil)

func (p *PercentScheduledDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledDelistingTierAdjuster) Adjust(item *ScheduledDelistingTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingScheduledDelistingTierAdjuster struct {
	Step float64
}

var _ ScheduledDelistingTierStep = (*RoundingScheduledDelistingTierAdjuster)(nil)

func (r *RoundingScheduledDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledDelistingTierAdjuster) Adjust(item *ScheduledDelistingTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapScheduledDelistingTierAdjuster struct {
	Cap float64
}

var _ ScheduledDelistingTierStep = (*CapScheduledDelistingTierAdjuster)(nil)

func (c *CapScheduledDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledDelistingTierAdjuster) Adjust(item *ScheduledDelistingTier, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScheduledDelistingTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledDelistingTierStep = (*FlaggedScheduledDelistingTierAdjuster)(nil)

func (f *FlaggedScheduledDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledDelistingTierAdjuster) Adjust(item *ScheduledDelistingTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleScheduledDelistingTierAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledDelistingTierStep = (*TitleScheduledDelistingTierAdjuster)(nil)

func (tsdta *TitleScheduledDelistingTierAdjuster) Describe() string {
	return "by title"
}

func (tsdta *TitleScheduledDelistingTierAdjuster) Adjust(item *ScheduledDelistingTier, value float64) float64 {
	factor, ok := tsdta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumScheduledDelistingTierAdjuster struct {
	Minimum float64
}

var _ ScheduledDelistingTierStep = (*MinimumScheduledDelistingTierAdjuster)(nil)

func (m *MinimumScheduledDelistingTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledDelistingTierAdjuster) Adjust(item *ScheduledDelistingTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScheduledDelistingTierEngine runs the scheduled delisting tier steps in order and keeps a trace of each.
type ScheduledDelistingTierEngine struct {
	Steps   []ScheduledDelistingTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledDelistingTierEngine) Price(item *ScheduledDelistingTier) float64 {
	current := item.EffectiveValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledDelistingTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledDelistingTierEngine) EvaluateAll(items []*ScheduledDelistingTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledDelistingTierEngine(flagsValue *flags.Registry) *ScheduledDelistingTierEngine {
	return &ScheduledDelistingTierEngine{
		Steps: []ScheduledDelistingTierStep{
			&PercentScheduledDelistingTierAdjuster{Percent: -22.6},
			&RoundingScheduledDelistingTierAdjuster{Step: 0.5},
			&CapScheduledDelistingTierAdjuster{Cap: 27271.0},
			&FlaggedScheduledDelistingTierAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-delisting-tier-rolling",
				Percent: 2.5,
			},
			&TitleScheduledDelistingTierAdjuster{
				Factors: map[string]float64{"north": 1.03, "south": 0.79, "retail": 0.7},
			},
			&MinimumScheduledDelistingTierAdjuster{Minimum: 27.6},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 11263.9,
	}
}

// ScheduledDelistingTierReport totals of scheduled delisting tiers by title.
type ScheduledDelistingTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledDelistingTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledDelistingTierReport) Render() string {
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

func BuildScheduledDelistingTierReport(title string, items []*ScheduledDelistingTier, clockValue clock.Clock) *ScheduledDelistingTierReport {
	groups := collections.GroupBy(items, func(entry *ScheduledDelistingTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledDelistingTier) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledDelistingTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledDelistingTierBudgetFit counts how many amounts fit in a budget of 87955.0, in order.
func ScheduledDelistingTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87955.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScheduledDelistingTierBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyScheduledDelistingTier names the band a scheduled delisting tier score falls in.
func ClassifyScheduledDelistingTier(score float64) string {
	if score < 17.0 {
		return "critical"
	}
	if score < 43.6 {
		return "medium"
	}
	return "ok"
}

// NormalizeScheduledDelistingTierCode puts a scheduled delisting tier code in its canonical SDT- form.
func NormalizeScheduledDelistingTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SDT-") {
		return clean
	}
	return fmt.Sprintf("SDT-%v", strings.ReplaceAll(clean, " ", "-"))
}
