// Package target holds the elasticity target records of pricingops's elasticity work, and the rules, stores,
// and calculations around them.
package target

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityTargetStatus where a elasticity target is in its life cycle.
type ElasticityTargetStatus string

const (
	ElasticityTargetStatusPlanned    ElasticityTargetStatus = "planned"
	ElasticityTargetStatusScheduled  ElasticityTargetStatus = "scheduled"
	ElasticityTargetStatusInProgress ElasticityTargetStatus = "in_progress"
	ElasticityTargetStatusCompleted  ElasticityTargetStatus = "completed"
	ElasticityTargetStatusCancelled  ElasticityTargetStatus = "cancelled"
)

// ElasticityTarget is one elasticity target, with what the planners need to act on it.
type ElasticityTarget struct {
	Code       string
	Label      string
	ShelfCode  string
	Approved   bool
	Pinned     bool
	Attributes map[string]string
	Reviewer   string
	Country    string
	Locale     string
	Capacity   int
	CreatedAt  int
	Status     ElasticityTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityTarget) IsTerminal() bool {
	switch e.Status {
	case ElasticityTargetStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityTarget) CanMoveTo(next ElasticityTargetStatus) bool {
	switch e.Status {
	case ElasticityTargetStatusPlanned:
		switch next {
		case ElasticityTargetStatusScheduled, ElasticityTargetStatusInProgress:
			return true
		}
		return false
	case ElasticityTargetStatusScheduled:
		return next == ElasticityTargetStatusInProgress || next == ElasticityTargetStatusCompleted
	case ElasticityTargetStatusInProgress:
		switch next {
		case ElasticityTargetStatusCancelled:
			return true
		}
		return false
	case ElasticityTargetStatusCompleted:
		switch next {
		case ElasticityTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityTarget) MoveTo(next ElasticityTargetStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity target %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	return nil
}

func (e *ElasticityTarget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Label)
}

func (e *ElasticityTarget) Attribute(key string, fallback string) string {
	found, ok := e.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (e *ElasticityTarget) AdjustedValue() float64 {
	return math.Round((float64(e.CreatedAt)-float64(e.Capacity))*100) / 100
}

func (e *ElasticityTarget) Copy() *ElasticityTarget {
	return &ElasticityTarget{
		Code:       e.Code,
		Label:      e.Label,
		ShelfCode:  e.ShelfCode,
		Approved:   e.Approved,
		Pinned:     e.Pinned,
		Attributes: e.Attributes,
		Reviewer:   e.Reviewer,
		Country:    e.Country,
		Locale:     e.Locale,
		Capacity:   e.Capacity,
		CreatedAt:  e.CreatedAt,
		Status:     e.Status,
	}
}

func (e *ElasticityTarget) GroupKey() string {
	return text.Normalize(e.Country)
}

// NewElasticityTarget starts a elasticity target in status planned.
func NewElasticityTarget(code string, label string) *ElasticityTarget {
	return &ElasticityTarget{
		Code:       code,
		Label:      label,
		ShelfCode:  "",
		Approved:   false,
		Pinned:     false,
		Attributes: map[string]string{},
		Reviewer:   "",
		Country:    "",
		Locale:     "",
		Capacity:   0,
		CreatedAt:  0,
		Status:     ElasticityTargetStatusPlanned,
	}
}

// ElasticityTargetStore keeps elasticity targets by code.
type ElasticityTargetStore interface {
	Find(code string) (*ElasticityTarget, bool)
	Save(item *ElasticityTarget)
	Remove(code string) bool
	List() []*ElasticityTarget
}

// MemoryElasticityTargetStore keeps records in memory, in the order they were first saved.
type MemoryElasticityTargetStore struct {
	Items map[string]*ElasticityTarget
	Order []string
}

var _ ElasticityTargetStore = (*MemoryElasticityTargetStore)(nil)

func (m *MemoryElasticityTargetStore) Find(code string) (*ElasticityTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityTargetStore) Save(item *ElasticityTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityTargetStore) Remove(code string) bool {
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

func (m *MemoryElasticityTargetStore) List() []*ElasticityTarget {
	out := []*ElasticityTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityTargetStore() ElasticityTargetStore {
	return &MemoryElasticityTargetStore{Items: map[string]*ElasticityTarget{}, Order: []string{}}
}

// CachedElasticityTargetStore serves reads from a short-lived cache in front of another store.
type CachedElasticityTargetStore struct {
	Inner  ElasticityTargetStore
	Cache  *cache.TTLCache[*ElasticityTarget]
	Hits   int
	Misses int
}

var _ ElasticityTargetStore = (*CachedElasticityTargetStore)(nil)

func (c *CachedElasticityTargetStore) Find(code string) (*ElasticityTarget, bool) {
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

func (c *CachedElasticityTargetStore) Save(item *ElasticityTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityTargetStore) List() []*ElasticityTarget {
	return c.Inner.List()
}

func NewCachedElasticityTargetStore(inner ElasticityTargetStore, ttl int, clockValue clock.Clock) ElasticityTargetStore {
	return &CachedElasticityTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityTargetQuery selects elasticity targets. Empty fields match all.
type ElasticityTargetQuery struct {
	Country     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (e *ElasticityTargetQuery) Matches(item *ElasticityTarget) bool {
	if e.Country != "" && text.Normalize(item.Country) != text.Normalize(e.Country) {
		return false
	}
	if item.Capacity < e.MinCapacity {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityTargetQuery) Apply(items []*ElasticityTarget) []*ElasticityTarget {
	matched := collections.Filter(items, func(candidate *ElasticityTarget) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityTargets(store ElasticityTargetStore, query *ElasticityTargetQuery) []*ElasticityTarget {
	return query.Apply(store.List())
}

// ElasticityTargetStep is one step of the elasticity target calculation.
type ElasticityTargetStep interface {
	Describe() string
	Adjust(item *ElasticityTarget, value float64) float64
}

type PercentElasticityTargetAdjuster struct {
	Percent float64
}

var _ ElasticityTargetStep = (*PercentElasticityTargetAdjuster)(nil)

func (p *PercentElasticityTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityTargetAdjuster) Adjust(item *ElasticityTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredElasticityTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ElasticityTargetStep = (*TieredElasticityTargetAdjuster)(nil)

func (teta *TieredElasticityTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teta.Bounds))
}

func (teta *TieredElasticityTargetAdjuster) Adjust(item *ElasticityTarget, value float64) float64 {
	for index := range len(teta.Bounds) {
		if value <= teta.Bounds[index] && index < len(teta.Rates) {
			return value * teta.Rates[index]
		}
	}
	return value
}

type RoundingElasticityTargetAdjuster struct {
	Step float64
}

var _ ElasticityTargetStep = (*RoundingElasticityTargetAdjuster)(nil)

func (r *RoundingElasticityTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityTargetAdjuster) Adjust(item *ElasticityTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryElasticityTargetAdjuster struct {
	Factors map[string]float64
}

var _ ElasticityTargetStep = (*CountryElasticityTargetAdjuster)(nil)

func (c *CountryElasticityTargetAdjuster) Describe() string {
	return "by country"
}

func (c *CountryElasticityTargetAdjuster) Adjust(item *ElasticityTarget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ElasticityTargetCapacityOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityTargetStep = (*ElasticityTargetCapacityOffsetAdjuster)(nil)

func (e *ElasticityTargetCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", e.Weight)
}

func (e *ElasticityTargetCapacityOffsetAdjuster) Adjust(item *ElasticityTarget, value float64) float64 {
	return value + float64(item.Capacity)*e.Weight
}

type FlaggedElasticityTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityTargetStep = (*FlaggedElasticityTargetAdjuster)(nil)

func (f *FlaggedElasticityTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityTargetAdjuster) Adjust(item *ElasticityTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ElasticityTargetEngine runs the elasticity target steps in order and keeps a trace of each.
type ElasticityTargetEngine struct {
	Steps   []ElasticityTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityTargetEngine) Price(item *ElasticityTarget) float64 {
	current := item.AdjustedValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityTargetEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityTargetEngine) EvaluateAll(items []*ElasticityTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityTargetEngine(flagsValue *flags.Registry) *ElasticityTargetEngine {
	return &ElasticityTargetEngine{
		Steps: []ElasticityTargetStep{
			&PercentElasticityTargetAdjuster{Percent: 12.1},
			&TieredElasticityTargetAdjuster{
				Bounds: []float64{6673.0, 7068.0, 7594.0},
				Rates:  []float64{1.18, 1.15, 0.99},
			},
			&RoundingElasticityTargetAdjuster{Step: 0.05},
			&CountryElasticityTargetAdjuster{
				Factors: map[string]float64{"west": 1.05, "north": 0.98, "south": 0.87},
			},
			&ElasticityTargetCapacityOffsetAdjuster{Weight: 0.77},
			&FlaggedElasticityTargetAdjuster{Flags: flagsValue, Flag: "elasticity-target-manual", Percent: -9.5},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 1224.0,
	}
}

// ElasticityTargetReport totals of elasticity targets by country.
type ElasticityTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityTargetReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityTargetReport(title string, items []*ElasticityTarget, clockValue clock.Clock) *ElasticityTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ElasticityTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ElasticityTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ElasticityTargetBudgetFit counts how many amounts fit in a budget of 4656.0, in order.
func ElasticityTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4656.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyElasticityTarget names the band a elasticity target score falls in.
func ClassifyElasticityTarget(score float64) string {
	if score < 1.9 {
		return "medium"
	}
	if score < 32.2 {
		return "elevated"
	}
	if score < 59.8 {
		return "ok"
	}
	if score < 64.9 {
		return "minimal"
	}
	return "low"
}
