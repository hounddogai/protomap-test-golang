package mapping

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

// LocalizationCycleStatus where a localization cycle is in its life cycle.
type LocalizationCycleStatus string

const (
	LocalizationCycleStatusProposed  LocalizationCycleStatus = "proposed"
	LocalizationCycleStatusApproved  LocalizationCycleStatus = "approved"
	LocalizationCycleStatusRejected  LocalizationCycleStatus = "rejected"
	LocalizationCycleStatusWithdrawn LocalizationCycleStatus = "withdrawn"
)

// LocalizationCycle is one localization cycle, with what the planners need to act on it.
type LocalizationCycle struct {
	Code      string
	Name      string
	TaxCode   string
	Approved  bool
	Currency  string
	Title     string
	UnitPrice float64
	SKU       string
	Region    string
	Phone     string
	Threshold float64
	Status    LocalizationCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationCycle) IsTerminal() bool {
	switch l.Status {
	case LocalizationCycleStatusWithdrawn:
		return true
	}
	return false
}

func (l *LocalizationCycle) CanMoveTo(next LocalizationCycleStatus) bool {
	switch l.Status {
	case LocalizationCycleStatusProposed:
		switch next {
		case LocalizationCycleStatusApproved:
			return true
		}
		return false
	case LocalizationCycleStatusApproved:
		return next == LocalizationCycleStatusRejected || next == LocalizationCycleStatusWithdrawn
	case LocalizationCycleStatusRejected:
		switch next {
		case LocalizationCycleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationCycle) MoveTo(next LocalizationCycleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization cycle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationCycle) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LocalizationCycle) AdjustedTotal() float64 {
	return math.Round((l.UnitPrice-l.Threshold)*100) / 100
}

func (l *LocalizationCycle) Copy() *LocalizationCycle {
	return &LocalizationCycle{
		Code:      l.Code,
		Name:      l.Name,
		TaxCode:   l.TaxCode,
		Approved:  l.Approved,
		Currency:  l.Currency,
		Title:     l.Title,
		UnitPrice: l.UnitPrice,
		SKU:       l.SKU,
		Region:    l.Region,
		Phone:     l.Phone,
		Threshold: l.Threshold,
		Status:    l.Status,
	}
}

func (l *LocalizationCycle) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLocalizationCycle starts a localization cycle in status proposed.
func NewLocalizationCycle(code string, name string) *LocalizationCycle {
	return &LocalizationCycle{
		Code:      code,
		Name:      name,
		TaxCode:   "",
		Approved:  false,
		Currency:  "",
		Title:     "",
		UnitPrice: 0.0,
		SKU:       "",
		Region:    "",
		Phone:     "",
		Threshold: 0.0,
		Status:    LocalizationCycleStatusProposed,
	}
}

// LocalizationCycleStore keeps localization cycles by code.
type LocalizationCycleStore interface {
	Find(code string) (*LocalizationCycle, bool)
	Save(item *LocalizationCycle)
	Remove(code string) bool
	List() []*LocalizationCycle
}

// MemoryLocalizationCycleStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationCycleStore struct {
	Items map[string]*LocalizationCycle
	Order []string
}

var _ LocalizationCycleStore = (*MemoryLocalizationCycleStore)(nil)

func (m *MemoryLocalizationCycleStore) Find(code string) (*LocalizationCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationCycleStore) Save(item *LocalizationCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationCycleStore) Remove(code string) bool {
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

func (m *MemoryLocalizationCycleStore) List() []*LocalizationCycle {
	out := []*LocalizationCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationCycleStore() LocalizationCycleStore {
	return &MemoryLocalizationCycleStore{Items: map[string]*LocalizationCycle{}, Order: []string{}}
}

// CachedLocalizationCycleStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationCycleStore struct {
	Inner  LocalizationCycleStore
	Cache  *cache.TTLCache[*LocalizationCycle]
	Hits   int
	Misses int
}

var _ LocalizationCycleStore = (*CachedLocalizationCycleStore)(nil)

func (c *CachedLocalizationCycleStore) Find(code string) (*LocalizationCycle, bool) {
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

func (c *CachedLocalizationCycleStore) Save(item *LocalizationCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationCycleStore) List() []*LocalizationCycle {
	return c.Inner.List()
}

func NewCachedLocalizationCycleStore(inner LocalizationCycleStore, ttl int, clockValue clock.Clock) LocalizationCycleStore {
	return &CachedLocalizationCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationCycle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationCycleQuery selects localization cycles. Empty fields match all.
type LocalizationCycleQuery struct {
	Region       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (l *LocalizationCycleQuery) Matches(item *LocalizationCycle) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Threshold < l.MinThreshold {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationCycleQuery) Apply(items []*LocalizationCycle) []*LocalizationCycle {
	matched := collections.Filter(items, func(candidate *LocalizationCycle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationCycles(store LocalizationCycleStore, query *LocalizationCycleQuery) []*LocalizationCycle {
	return query.Apply(store.List())
}

// LocalizationCycleModifier is one step of the localization cycle calculation.
type LocalizationCycleModifier interface {
	Describe() string
	Adjust(item *LocalizationCycle, value float64) float64
}

type RoundingLocalizationCycleAdjuster struct {
	Step float64
}

var _ LocalizationCycleModifier = (*RoundingLocalizationCycleAdjuster)(nil)

func (r *RoundingLocalizationCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationCycleAdjuster) Adjust(item *LocalizationCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredLocalizationCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationCycleModifier = (*TieredLocalizationCycleAdjuster)(nil)

func (tlca *TieredLocalizationCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlca.Bounds))
}

func (tlca *TieredLocalizationCycleAdjuster) Adjust(item *LocalizationCycle, value float64) float64 {
	for index := range len(tlca.Bounds) {
		if value <= tlca.Bounds[index] && index < len(tlca.Rates) {
			return value * tlca.Rates[index]
		}
	}
	return value
}

type CapLocalizationCycleAdjuster struct {
	Cap float64
}

var _ LocalizationCycleModifier = (*CapLocalizationCycleAdjuster)(nil)

func (c *CapLocalizationCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationCycleAdjuster) Adjust(item *LocalizationCycle, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLocalizationCycleAdjuster struct {
	Minimum float64
}

var _ LocalizationCycleModifier = (*MinimumLocalizationCycleAdjuster)(nil)

func (m *MinimumLocalizationCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationCycleAdjuster) Adjust(item *LocalizationCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocalizationCycleThresholdOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationCycleModifier = (*LocalizationCycleThresholdOffsetAdjuster)(nil)

func (l *LocalizationCycleThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", l.Weight)
}

func (l *LocalizationCycleThresholdOffsetAdjuster) Adjust(item *LocalizationCycle, value float64) float64 {
	return value + item.Threshold*l.Weight
}

type PercentLocalizationCycleAdjuster struct {
	Percent float64
}

var _ LocalizationCycleModifier = (*PercentLocalizationCycleAdjuster)(nil)

func (p *PercentLocalizationCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationCycleAdjuster) Adjust(item *LocalizationCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LocalizationCycleEngine runs the localization cycle steps in order and keeps a trace of each.
type LocalizationCycleEngine struct {
	Steps   []LocalizationCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationCycleEngine) Run(item *LocalizationCycle) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LocalizationCycleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationCycleEngine) EvaluateAll(items []*LocalizationCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLocalizationCycleEngine() *LocalizationCycleEngine {
	return &LocalizationCycleEngine{
		Steps: []LocalizationCycleModifier{
			&RoundingLocalizationCycleAdjuster{Step: 5.0},
			&TieredLocalizationCycleAdjuster{
				Bounds: []float64{4111.0, 6023.0, 6966.0, 7029.0},
				Rates:  []float64{0.93, 0.9, 1.12, 0.81},
			},
			&CapLocalizationCycleAdjuster{Cap: 26233.0},
			&MinimumLocalizationCycleAdjuster{Minimum: 21.9},
			&LocalizationCycleThresholdOffsetAdjuster{Weight: 1.83},
			&PercentLocalizationCycleAdjuster{Percent: -6.7},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 97426.3,
	}
}

// LocalizationCycleReport totals of localization cycles by region.
type LocalizationCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationCycleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationCycleReport(title string, items []*LocalizationCycle, clockValue clock.Clock) *LocalizationCycleReport {
	groups := collections.GroupBy(items, func(entry *LocalizationCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationCycle) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LocalizationCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LocalizationCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeLocalizationCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyLocalizationCycle names the band a localization cycle score falls in.
func ClassifyLocalizationCycle(score float64) string {
	if score < 63.5 {
		return "ok"
	}
	if score < 79.2 {
		return "high"
	}
	if score < 89.2 {
		return "minimal"
	}
	return "low"
}
