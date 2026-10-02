package estimate

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockAdjustmentStatus where a safety stock adjustment is in its life cycle.
type SafetyStockAdjustmentStatus string

const (
	SafetyStockAdjustmentStatusNew     SafetyStockAdjustmentStatus = "new"
	SafetyStockAdjustmentStatusQueued  SafetyStockAdjustmentStatus = "queued"
	SafetyStockAdjustmentStatusRunning SafetyStockAdjustmentStatus = "running"
	SafetyStockAdjustmentStatusDone    SafetyStockAdjustmentStatus = "done"
	SafetyStockAdjustmentStatusFailed  SafetyStockAdjustmentStatus = "failed"
)

// SafetyStockAdjustment is the record of a safety stock adjustment and its current status.
type SafetyStockAdjustment struct {
	Code      string
	Label     string
	Cost      float64
	GraceDays int
	Notes     string
	Status    SafetyStockAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockAdjustment) IsTerminal() bool {
	switch s.Status {
	case SafetyStockAdjustmentStatusFailed:
		return true
	}
	return false
}

func (s *SafetyStockAdjustment) CanMoveTo(next SafetyStockAdjustmentStatus) bool {
	switch s.Status {
	case SafetyStockAdjustmentStatusNew:
		switch next {
		case SafetyStockAdjustmentStatusFailed:
			return true
		}
		return false
	case SafetyStockAdjustmentStatusQueued:
		switch next {
		case SafetyStockAdjustmentStatusRunning, SafetyStockAdjustmentStatusFailed:
			return true
		}
		return false
	case SafetyStockAdjustmentStatusRunning:
		switch next {
		case SafetyStockAdjustmentStatusFailed:
			return true
		}
		return false
	case SafetyStockAdjustmentStatusDone:
		switch next {
		case SafetyStockAdjustmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockAdjustment) MoveTo(next SafetyStockAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SafetyStockAdjustment) NetLoad() float64 {
	return math.Round((float64(s.GraceDays)+s.Cost)*100) / 100
}

func (s *SafetyStockAdjustment) Copy() *SafetyStockAdjustment {
	return &SafetyStockAdjustment{
		Code:      s.Code,
		Label:     s.Label,
		Cost:      s.Cost,
		GraceDays: s.GraceDays,
		Notes:     s.Notes,
		Status:    s.Status,
	}
}

func (s *SafetyStockAdjustment) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSafetyStockAdjustment starts a safety stock adjustment in status new.
func NewSafetyStockAdjustment(code string, label string) *SafetyStockAdjustment {
	return &SafetyStockAdjustment{
		Code:      code,
		Label:     label,
		Cost:      0.0,
		GraceDays: 0,
		Notes:     "",
		Status:    SafetyStockAdjustmentStatusNew,
	}
}

// SafetyStockAdjustmentStore keeps safety stock adjustments by code.
type SafetyStockAdjustmentStore interface {
	Find(code string) (*SafetyStockAdjustment, bool)
	Save(item *SafetyStockAdjustment)
	Remove(code string) bool
	List() []*SafetyStockAdjustment
}

// MemorySafetyStockAdjustmentStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockAdjustmentStore struct {
	Items map[string]*SafetyStockAdjustment
	Order []string
}

var _ SafetyStockAdjustmentStore = (*MemorySafetyStockAdjustmentStore)(nil)

func (m *MemorySafetyStockAdjustmentStore) Find(code string) (*SafetyStockAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockAdjustmentStore) Save(item *SafetyStockAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockAdjustmentStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemorySafetyStockAdjustmentStore) List() []*SafetyStockAdjustment {
	out := []*SafetyStockAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockAdjustmentStore() SafetyStockAdjustmentStore {
	return &MemorySafetyStockAdjustmentStore{Items: map[string]*SafetyStockAdjustment{}, Order: []string{}}
}

// CachedSafetyStockAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockAdjustmentStore struct {
	Inner  SafetyStockAdjustmentStore
	Cache  *cache.TTLCache[*SafetyStockAdjustment]
	Hits   int
	Misses int
}

var _ SafetyStockAdjustmentStore = (*CachedSafetyStockAdjustmentStore)(nil)

func (c *CachedSafetyStockAdjustmentStore) Find(code string) (*SafetyStockAdjustment, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedSafetyStockAdjustmentStore) Save(item *SafetyStockAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockAdjustmentStore) List() []*SafetyStockAdjustment {
	return c.Inner.List()
}

func NewCachedSafetyStockAdjustmentStore(inner SafetyStockAdjustmentStore, ttl int, clockValue clock.Clock) SafetyStockAdjustmentStore {
	return &CachedSafetyStockAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockAdjustment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockAdjustmentQuery selects safety stock adjustments. Empty fields match all.
type SafetyStockAdjustmentQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *SafetyStockAdjustmentQuery) Matches(item *SafetyStockAdjustment) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockAdjustmentQuery) Apply(items []*SafetyStockAdjustment) []*SafetyStockAdjustment {
	matched := collections.Filter(items, func(candidate *SafetyStockAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockAdjustments(store SafetyStockAdjustmentStore, query *SafetyStockAdjustmentQuery) []*SafetyStockAdjustment {
	return query.Apply(store.List())
}

// SafetyStockAdjustmentStep is one step of the safety stock adjustment calculation.
type SafetyStockAdjustmentStep interface {
	Describe() string
	Adjust(item *SafetyStockAdjustment, value float64) float64
}

type MinimumSafetyStockAdjustmentAdjuster struct {
	Minimum float64
}

var _ SafetyStockAdjustmentStep = (*MinimumSafetyStockAdjustmentAdjuster)(nil)

func (m *MinimumSafetyStockAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockAdjustmentAdjuster) Adjust(item *SafetyStockAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSafetyStockAdjustmentAdjuster struct {
	Percent float64
}

var _ SafetyStockAdjustmentStep = (*PercentSafetyStockAdjustmentAdjuster)(nil)

func (p *PercentSafetyStockAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockAdjustmentAdjuster) Adjust(item *SafetyStockAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SafetyStockAdjustmentCostOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockAdjustmentStep = (*SafetyStockAdjustmentCostOffsetAdjuster)(nil)

func (s *SafetyStockAdjustmentCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", s.Weight)
}

func (s *SafetyStockAdjustmentCostOffsetAdjuster) Adjust(item *SafetyStockAdjustment, value float64) float64 {
	return value + item.Cost*s.Weight
}

type LabelSafetyStockAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockAdjustmentStep = (*LabelSafetyStockAdjustmentAdjuster)(nil)

func (l *LabelSafetyStockAdjustmentAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSafetyStockAdjustmentAdjuster) Adjust(item *SafetyStockAdjustment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingSafetyStockAdjustmentAdjuster struct {
	Step float64
}

var _ SafetyStockAdjustmentStep = (*RoundingSafetyStockAdjustmentAdjuster)(nil)

func (r *RoundingSafetyStockAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockAdjustmentAdjuster) Adjust(item *SafetyStockAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// SafetyStockAdjustmentEngine runs the safety stock adjustment steps in order and keeps a trace of each.
type SafetyStockAdjustmentEngine struct {
	Steps   []SafetyStockAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockAdjustmentEngine) Compute(item *SafetyStockAdjustment) float64 {
	current := item.NetLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockAdjustmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockAdjustmentEngine) EvaluateAll(items []*SafetyStockAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSafetyStockAdjustmentEngine() *SafetyStockAdjustmentEngine {
	return &SafetyStockAdjustmentEngine{
		Steps: []SafetyStockAdjustmentStep{
			&MinimumSafetyStockAdjustmentAdjuster{Minimum: 4.9},
			&PercentSafetyStockAdjustmentAdjuster{Percent: 0.4},
			&SafetyStockAdjustmentCostOffsetAdjuster{Weight: 1.7},
			&LabelSafetyStockAdjustmentAdjuster{
				Factors: map[string]float64{"central": 0.93, "east": 0.81, "retail": 1.08},
			},
			&RoundingSafetyStockAdjustmentAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 47119.8,
	}
}

// SafetyStockAdjustmentView how screens and exports show a safety stock adjustment.
type SafetyStockAdjustmentView struct {
	Code        string
	Label       string
	Cost        string
	GraceDays   string
	Notes       string
	StatusLabel string
}

func ToSafetyStockAdjustmentView(item *SafetyStockAdjustment) *SafetyStockAdjustmentView {
	return &SafetyStockAdjustmentView{
		Code:        item.Code,
		Label:       item.Label,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Notes:       text.Truncate(item.Notes, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockAdjustmentViews(items []*SafetyStockAdjustment) []*SafetyStockAdjustmentView {
	views := []*SafetyStockAdjustmentView{}
	for _, item := range items {
		views = append(views, ToSafetyStockAdjustmentView(item))
	}
	return views
}

func SumSafetyStockAdjustmentView(view *SafetyStockAdjustmentView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedCost + float64(parsedGraceDays), nil
}

// SafetyStockAdjustmentReport totals of safety stock adjustments by label.
type SafetyStockAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockAdjustmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildSafetyStockAdjustmentReport(title string, items []*SafetyStockAdjustment, clockValue clock.Clock) *SafetyStockAdjustmentReport {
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
	return &SafetyStockAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockAdjustmentBudgetFit counts how many amounts fit in a budget of 77990.0, in order.
func SafetyStockAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77990.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SafetyStockAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
