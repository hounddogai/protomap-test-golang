// Package metric holds the ship from store metric records of omnichannel's ship from store work, and the
// rules, stores, and calculations around them.
package metric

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreMetricStatus where a ship from store metric is in its life cycle.
type ShipFromStoreMetricStatus string

const (
	ShipFromStoreMetricStatusPlanned    ShipFromStoreMetricStatus = "planned"
	ShipFromStoreMetricStatusScheduled  ShipFromStoreMetricStatus = "scheduled"
	ShipFromStoreMetricStatusInProgress ShipFromStoreMetricStatus = "in_progress"
	ShipFromStoreMetricStatusCompleted  ShipFromStoreMetricStatus = "completed"
	ShipFromStoreMetricStatusCancelled  ShipFromStoreMetricStatus = "cancelled"
)

// ShipFromStoreMetric is the record of a ship from store metric and its current status.
type ShipFromStoreMetric struct {
	Code      string
	Label     string
	GraceDays int
	UnitPrice float64
	PackSize  int
	Status    ShipFromStoreMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreMetric) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreMetricStatusCancelled:
		return true
	}
	return false
}

func (s *ShipFromStoreMetric) CanMoveTo(next ShipFromStoreMetricStatus) bool {
	switch s.Status {
	case ShipFromStoreMetricStatusPlanned:
		switch next {
		case ShipFromStoreMetricStatusInProgress, ShipFromStoreMetricStatusCompleted:
			return true
		}
		return false
	case ShipFromStoreMetricStatusScheduled:
		switch next {
		case ShipFromStoreMetricStatusCancelled:
			return true
		}
		return false
	case ShipFromStoreMetricStatusInProgress:
		return next == ShipFromStoreMetricStatusCompleted || next == ShipFromStoreMetricStatusCancelled
	case ShipFromStoreMetricStatusCompleted:
		switch next {
		case ShipFromStoreMetricStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreMetric) MoveTo(next ShipFromStoreMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreMetric) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShipFromStoreMetric) EffectiveVolume() float64 {
	return math.Round((float64(s.GraceDays)+float64(s.PackSize))*100) / 100
}

func (s *ShipFromStoreMetric) Copy() *ShipFromStoreMetric {
	return &ShipFromStoreMetric{
		Code:      s.Code,
		Label:     s.Label,
		GraceDays: s.GraceDays,
		UnitPrice: s.UnitPrice,
		PackSize:  s.PackSize,
		Status:    s.Status,
	}
}

func (s *ShipFromStoreMetric) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShipFromStoreMetric starts a ship from store metric in status planned.
func NewShipFromStoreMetric(code string, label string) *ShipFromStoreMetric {
	return &ShipFromStoreMetric{
		Code:      code,
		Label:     label,
		GraceDays: 0,
		UnitPrice: 0.0,
		PackSize:  0,
		Status:    ShipFromStoreMetricStatusPlanned,
	}
}

// ShipFromStoreMetricStore keeps ship from store metrics by code.
type ShipFromStoreMetricStore interface {
	Find(code string) (*ShipFromStoreMetric, bool)
	Save(item *ShipFromStoreMetric)
	Remove(code string) bool
	List() []*ShipFromStoreMetric
}

// MemoryShipFromStoreMetricStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreMetricStore struct {
	Items map[string]*ShipFromStoreMetric
	Order []string
}

var _ ShipFromStoreMetricStore = (*MemoryShipFromStoreMetricStore)(nil)

func (m *MemoryShipFromStoreMetricStore) Find(code string) (*ShipFromStoreMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreMetricStore) Save(item *ShipFromStoreMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreMetricStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreMetricStore) List() []*ShipFromStoreMetric {
	out := []*ShipFromStoreMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreMetricStore() ShipFromStoreMetricStore {
	return &MemoryShipFromStoreMetricStore{Items: map[string]*ShipFromStoreMetric{}, Order: []string{}}
}

// CachedShipFromStoreMetricStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreMetricStore struct {
	Inner  ShipFromStoreMetricStore
	Cache  *cache.TTLCache[*ShipFromStoreMetric]
	Hits   int
	Misses int
}

var _ ShipFromStoreMetricStore = (*CachedShipFromStoreMetricStore)(nil)

func (c *CachedShipFromStoreMetricStore) Find(code string) (*ShipFromStoreMetric, bool) {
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

func (c *CachedShipFromStoreMetricStore) Save(item *ShipFromStoreMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreMetricStore) List() []*ShipFromStoreMetric {
	return c.Inner.List()
}

func NewCachedShipFromStoreMetricStore(inner ShipFromStoreMetricStore, ttl int, clockValue clock.Clock) ShipFromStoreMetricStore {
	return &CachedShipFromStoreMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreMetricQuery selects ship from store metrics. Empty fields match all.
type ShipFromStoreMetricQuery struct {
	Label        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (s *ShipFromStoreMetricQuery) Matches(item *ShipFromStoreMetric) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.UnitPrice < s.MinUnitPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreMetricQuery) Apply(items []*ShipFromStoreMetric) []*ShipFromStoreMetric {
	matched := collections.Filter(items, func(candidate *ShipFromStoreMetric) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreMetrics(store ShipFromStoreMetricStore, query *ShipFromStoreMetricQuery) []*ShipFromStoreMetric {
	return query.Apply(store.List())
}

// ShipFromStoreMetricFactor is one step of the ship from store metric calculation.
type ShipFromStoreMetricFactor interface {
	Describe() string
	Adjust(item *ShipFromStoreMetric, value float64) float64
}

type PercentShipFromStoreMetricAdjuster struct {
	Percent float64
}

var _ ShipFromStoreMetricFactor = (*PercentShipFromStoreMetricAdjuster)(nil)

func (p *PercentShipFromStoreMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreMetricAdjuster) Adjust(item *ShipFromStoreMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelShipFromStoreMetricAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreMetricFactor = (*LabelShipFromStoreMetricAdjuster)(nil)

func (l *LabelShipFromStoreMetricAdjuster) Describe() string {
	return "by label"
}

func (l *LabelShipFromStoreMetricAdjuster) Adjust(item *ShipFromStoreMetric, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumShipFromStoreMetricAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreMetricFactor = (*MinimumShipFromStoreMetricAdjuster)(nil)

func (m *MinimumShipFromStoreMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreMetricAdjuster) Adjust(item *ShipFromStoreMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedShipFromStoreMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStoreMetricFactor = (*FlaggedShipFromStoreMetricAdjuster)(nil)

func (f *FlaggedShipFromStoreMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStoreMetricAdjuster) Adjust(item *ShipFromStoreMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ShipFromStoreMetricGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreMetricFactor = (*ShipFromStoreMetricGraceDaysOffsetAdjuster)(nil)

func (s *ShipFromStoreMetricGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", s.Weight)
}

func (s *ShipFromStoreMetricGraceDaysOffsetAdjuster) Adjust(item *ShipFromStoreMetric, value float64) float64 {
	return value + float64(item.GraceDays)*s.Weight
}

type RoundingShipFromStoreMetricAdjuster struct {
	Step float64
}

var _ ShipFromStoreMetricFactor = (*RoundingShipFromStoreMetricAdjuster)(nil)

func (r *RoundingShipFromStoreMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreMetricAdjuster) Adjust(item *ShipFromStoreMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShipFromStoreMetricEngine runs the ship from store metric steps in order and keeps a trace of each.
type ShipFromStoreMetricEngine struct {
	Steps   []ShipFromStoreMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreMetricEngine) Price(item *ShipFromStoreMetric) float64 {
	current := item.EffectiveVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShipFromStoreMetricEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreMetricEngine) EvaluateAll(items []*ShipFromStoreMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStoreMetricEngine(flagsValue *flags.Registry) *ShipFromStoreMetricEngine {
	return &ShipFromStoreMetricEngine{
		Steps: []ShipFromStoreMetricFactor{
			&PercentShipFromStoreMetricAdjuster{Percent: -14.4},
			&LabelShipFromStoreMetricAdjuster{
				Factors: map[string]float64{"west": 0.86, "south": 1.16, "central": 1.02},
			},
			&MinimumShipFromStoreMetricAdjuster{Minimum: 20.4},
			&FlaggedShipFromStoreMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-metric-primary",
				Percent: 10.0,
			},
			&ShipFromStoreMetricGraceDaysOffsetAdjuster{Weight: 1.06},
			&RoundingShipFromStoreMetricAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 30110.3,
	}
}

// ShipFromStoreMetricView how screens and exports show a ship from store metric.
type ShipFromStoreMetricView struct {
	CodeText    string
	Label       string
	GraceDays   string
	UnitPrice   string
	PackSize    string
	StatusLabel string
}

func ToShipFromStoreMetricView(item *ShipFromStoreMetric) *ShipFromStoreMetricView {
	return &ShipFromStoreMetricView{
		CodeText:    item.Code,
		Label:       item.Label,
		GraceDays:   strconv.Itoa(item.GraceDays),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreMetricViews(items []*ShipFromStoreMetric) []*ShipFromStoreMetricView {
	views := []*ShipFromStoreMetricView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreMetricView(item))
	}
	return views
}

func SumShipFromStoreMetricView(view *ShipFromStoreMetricView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedGraceDays) + parsedUnitPrice + float64(parsedPackSize), nil
}

// ShipFromStoreMetricReport totals of ship from store metrics by label.
type ShipFromStoreMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreMetricReport) Render() string {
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

func BuildShipFromStoreMetricReport(title string, items []*ShipFromStoreMetric, clockValue clock.Clock) *ShipFromStoreMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &ShipFromStoreMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyShipFromStoreMetric names the band a ship from store metric score falls in.
func ClassifyShipFromStoreMetric(score float64) string {
	if score < 59.9 {
		return "watch"
	}
	if score < 63.9 {
		return "high"
	}
	return "low"
}

func ShipFromStoreMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
