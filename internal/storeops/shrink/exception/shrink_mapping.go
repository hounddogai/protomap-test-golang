package exception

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

// ShrinkMappingStatus where a shrink mapping is in its life cycle.
type ShrinkMappingStatus string

const (
	ShrinkMappingStatusPlanned    ShrinkMappingStatus = "planned"
	ShrinkMappingStatusScheduled  ShrinkMappingStatus = "scheduled"
	ShrinkMappingStatusInProgress ShrinkMappingStatus = "in_progress"
	ShrinkMappingStatusCompleted  ShrinkMappingStatus = "completed"
	ShrinkMappingStatusCancelled  ShrinkMappingStatus = "cancelled"
)

// ShrinkMapping is a shrink mapping. Its code is unique within a tenant.
type ShrinkMapping struct {
	Code      string
	Label     string
	ListPrice float64
	Locale    string
	Maximum   float64
	Title     string
	ShelfCode string
	Threshold float64
	Status    ShrinkMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkMapping) IsTerminal() bool {
	switch s.Status {
	case ShrinkMappingStatusCancelled:
		return true
	}
	return false
}

func (s *ShrinkMapping) CanMoveTo(next ShrinkMappingStatus) bool {
	switch s.Status {
	case ShrinkMappingStatusPlanned:
		return next == ShrinkMappingStatusCancelled
	case ShrinkMappingStatusScheduled:
		switch next {
		case ShrinkMappingStatusInProgress, ShrinkMappingStatusCancelled:
			return true
		}
		return false
	case ShrinkMappingStatusInProgress:
		switch next {
		case ShrinkMappingStatusCompleted, ShrinkMappingStatusCancelled:
			return true
		}
		return false
	case ShrinkMappingStatusCompleted:
		switch next {
		case ShrinkMappingStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkMapping) MoveTo(next ShrinkMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkMapping) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShrinkMapping) AdjustedValue() float64 {
	return math.Round(s.ListPrice*s.Maximum*100) / 100
}

func (s *ShrinkMapping) Copy() *ShrinkMapping {
	return &ShrinkMapping{
		Code:      s.Code,
		Label:     s.Label,
		ListPrice: s.ListPrice,
		Locale:    s.Locale,
		Maximum:   s.Maximum,
		Title:     s.Title,
		ShelfCode: s.ShelfCode,
		Threshold: s.Threshold,
		Status:    s.Status,
	}
}

func (s *ShrinkMapping) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewShrinkMapping starts a shrink mapping in status planned.
func NewShrinkMapping(code string, label string) *ShrinkMapping {
	return &ShrinkMapping{
		Code:      code,
		Label:     label,
		ListPrice: 0.0,
		Locale:    "",
		Maximum:   0.0,
		Title:     "",
		ShelfCode: "",
		Threshold: 0.0,
		Status:    ShrinkMappingStatusPlanned,
	}
}

// ShrinkMappingStore keeps shrink mappings by code.
type ShrinkMappingStore interface {
	Find(code string) (*ShrinkMapping, bool)
	Save(item *ShrinkMapping)
	Remove(code string) bool
	List() []*ShrinkMapping
}

// MemoryShrinkMappingStore keeps records in memory, in the order they were first saved.
type MemoryShrinkMappingStore struct {
	Items map[string]*ShrinkMapping
	Order []string
}

var _ ShrinkMappingStore = (*MemoryShrinkMappingStore)(nil)

func (m *MemoryShrinkMappingStore) Find(code string) (*ShrinkMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkMappingStore) Save(item *ShrinkMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkMappingStore) Remove(code string) bool {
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

func (m *MemoryShrinkMappingStore) List() []*ShrinkMapping {
	out := []*ShrinkMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkMappingStore() ShrinkMappingStore {
	return &MemoryShrinkMappingStore{Items: map[string]*ShrinkMapping{}, Order: []string{}}
}

// CachedShrinkMappingStore serves reads from a short-lived cache in front of another store.
type CachedShrinkMappingStore struct {
	Inner  ShrinkMappingStore
	Cache  *cache.TTLCache[*ShrinkMapping]
	Hits   int
	Misses int
}

var _ ShrinkMappingStore = (*CachedShrinkMappingStore)(nil)

func (c *CachedShrinkMappingStore) Find(code string) (*ShrinkMapping, bool) {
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

func (c *CachedShrinkMappingStore) Save(item *ShrinkMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkMappingStore) List() []*ShrinkMapping {
	return c.Inner.List()
}

func NewCachedShrinkMappingStore(inner ShrinkMappingStore, ttl int, clockValue clock.Clock) ShrinkMappingStore {
	return &CachedShrinkMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkMappingQuery selects shrink mappings. Empty fields match all.
type ShrinkMappingQuery struct {
	Locale       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *ShrinkMappingQuery) Matches(item *ShrinkMapping) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkMappingQuery) Apply(items []*ShrinkMapping) []*ShrinkMapping {
	matched := collections.Filter(items, func(candidate *ShrinkMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkMappings(store ShrinkMappingStore, query *ShrinkMappingQuery) []*ShrinkMapping {
	return query.Apply(store.List())
}

// ShrinkMappingStep is one step of the shrink mapping calculation.
type ShrinkMappingStep interface {
	Describe() string
	Adjust(item *ShrinkMapping, value float64) float64
}

type RoundingShrinkMappingAdjuster struct {
	Step float64
}

var _ ShrinkMappingStep = (*RoundingShrinkMappingAdjuster)(nil)

func (r *RoundingShrinkMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkMappingAdjuster) Adjust(item *ShrinkMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredShrinkMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkMappingStep = (*TieredShrinkMappingAdjuster)(nil)

func (tsma *TieredShrinkMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsma.Bounds))
}

func (tsma *TieredShrinkMappingAdjuster) Adjust(item *ShrinkMapping, value float64) float64 {
	for index := range len(tsma.Bounds) {
		if value <= tsma.Bounds[index] && index < len(tsma.Rates) {
			return value * tsma.Rates[index]
		}
	}
	return value
}

type FlaggedShrinkMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkMappingStep = (*FlaggedShrinkMappingAdjuster)(nil)

func (f *FlaggedShrinkMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkMappingAdjuster) Adjust(item *ShrinkMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentShrinkMappingAdjuster struct {
	Percent float64
}

var _ ShrinkMappingStep = (*PercentShrinkMappingAdjuster)(nil)

func (p *PercentShrinkMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkMappingAdjuster) Adjust(item *ShrinkMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleShrinkMappingAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkMappingStep = (*LocaleShrinkMappingAdjuster)(nil)

func (l *LocaleShrinkMappingAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleShrinkMappingAdjuster) Adjust(item *ShrinkMapping, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShrinkMappingEngine runs the shrink mapping steps in order and keeps a trace of each.
type ShrinkMappingEngine struct {
	Steps   []ShrinkMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkMappingEngine) Compute(item *ShrinkMapping) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkMappingEngine) EvaluateAll(items []*ShrinkMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShrinkMappingEngine(flagsValue *flags.Registry) *ShrinkMappingEngine {
	return &ShrinkMappingEngine{
		Steps: []ShrinkMappingStep{
			&RoundingShrinkMappingAdjuster{Step: 0.25},
			&TieredShrinkMappingAdjuster{Bounds: []float64{6977.0, 7243.0}, Rates: []float64{0.85, 1.16}},
			&FlaggedShrinkMappingAdjuster{Flags: flagsValue, Flag: "shrink-mapping-lenient", Percent: -4.0},
			&PercentShrinkMappingAdjuster{Percent: -8.1},
			&LocaleShrinkMappingAdjuster{Factors: map[string]float64{"online": 1.18, "west": 1.24}},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 16050.0,
	}
}

// ShrinkMappingReport totals of shrink mappings by locale.
type ShrinkMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkMappingReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildShrinkMappingReport(title string, items []*ShrinkMapping, clockValue clock.Clock) *ShrinkMappingReport {
	groups := collections.GroupBy(items, func(entry *ShrinkMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkMapping) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyShrinkMapping names the band a shrink mapping score falls in.
func ClassifyShrinkMapping(score float64) string {
	if score < 2.6 {
		return "high"
	}
	if score < 74.9 {
		return "minimal"
	}
	if score < 93.4 {
		return "critical"
	}
	return "watch"
}

func ShrinkMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
