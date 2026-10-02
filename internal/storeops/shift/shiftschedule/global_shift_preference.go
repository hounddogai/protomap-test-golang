package shiftschedule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalShiftPreferenceStatus where a global shift preference is in its life cycle.
type GlobalShiftPreferenceStatus string

const (
	GlobalShiftPreferenceStatusPlanned    GlobalShiftPreferenceStatus = "planned"
	GlobalShiftPreferenceStatusScheduled  GlobalShiftPreferenceStatus = "scheduled"
	GlobalShiftPreferenceStatusInProgress GlobalShiftPreferenceStatus = "in_progress"
	GlobalShiftPreferenceStatusCompleted  GlobalShiftPreferenceStatus = "completed"
	GlobalShiftPreferenceStatusCancelled  GlobalShiftPreferenceStatus = "cancelled"
)

// GlobalShiftPreference is one global shift preference, with what the planners need to act on it.
type GlobalShiftPreference struct {
	Code         string
	Title        string
	UnitPrice    float64
	ReorderPoint int
	Margin       float64
	Retries      int
	BasketSize   int
	Status       GlobalShiftPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalShiftPreference) IsTerminal() bool {
	switch g.Status {
	case GlobalShiftPreferenceStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalShiftPreference) CanMoveTo(next GlobalShiftPreferenceStatus) bool {
	switch g.Status {
	case GlobalShiftPreferenceStatusPlanned:
		switch next {
		case GlobalShiftPreferenceStatusScheduled:
			return true
		}
		return false
	case GlobalShiftPreferenceStatusScheduled:
		switch next {
		case GlobalShiftPreferenceStatusInProgress, GlobalShiftPreferenceStatusCancelled:
			return true
		}
		return false
	case GlobalShiftPreferenceStatusInProgress:
		return next == GlobalShiftPreferenceStatusCancelled
	case GlobalShiftPreferenceStatusCompleted:
		return next == GlobalShiftPreferenceStatusCancelled
	}
	return false
}

func (g *GlobalShiftPreference) MoveTo(next GlobalShiftPreferenceStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global shift preference %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalShiftPreference) Label() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Title)
}

func (g *GlobalShiftPreference) WeightedLoad() float64 {
	return math.Round((float64(g.BasketSize)-float64(g.ReorderPoint))*100) / 100
}

func (g *GlobalShiftPreference) Copy() *GlobalShiftPreference {
	return &GlobalShiftPreference{
		Code:         g.Code,
		Title:        g.Title,
		UnitPrice:    g.UnitPrice,
		ReorderPoint: g.ReorderPoint,
		Margin:       g.Margin,
		Retries:      g.Retries,
		BasketSize:   g.BasketSize,
		Status:       g.Status,
	}
}

func (g *GlobalShiftPreference) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalShiftPreference starts a global shift preference in status planned.
func NewGlobalShiftPreference(code string, title string) *GlobalShiftPreference {
	return &GlobalShiftPreference{
		Code:         code,
		Title:        title,
		UnitPrice:    0.0,
		ReorderPoint: 0,
		Margin:       0.0,
		Retries:      0,
		BasketSize:   0,
		Status:       GlobalShiftPreferenceStatusPlanned,
	}
}

// GlobalShiftPreferenceStore keeps global shift preferences by code.
type GlobalShiftPreferenceStore interface {
	Find(code string) (*GlobalShiftPreference, bool)
	Save(item *GlobalShiftPreference)
	Remove(code string) bool
	List() []*GlobalShiftPreference
}

// MemoryGlobalShiftPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryGlobalShiftPreferenceStore struct {
	Items map[string]*GlobalShiftPreference
	Order []string
}

var _ GlobalShiftPreferenceStore = (*MemoryGlobalShiftPreferenceStore)(nil)

func (m *MemoryGlobalShiftPreferenceStore) Find(code string) (*GlobalShiftPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalShiftPreferenceStore) Save(item *GlobalShiftPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalShiftPreferenceStore) Remove(code string) bool {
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

func (m *MemoryGlobalShiftPreferenceStore) List() []*GlobalShiftPreference {
	out := []*GlobalShiftPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalShiftPreferenceStore() GlobalShiftPreferenceStore {
	return &MemoryGlobalShiftPreferenceStore{Items: map[string]*GlobalShiftPreference{}, Order: []string{}}
}

// CachedGlobalShiftPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedGlobalShiftPreferenceStore struct {
	Inner  GlobalShiftPreferenceStore
	Cache  *cache.TTLCache[*GlobalShiftPreference]
	Hits   int
	Misses int
}

var _ GlobalShiftPreferenceStore = (*CachedGlobalShiftPreferenceStore)(nil)

func (c *CachedGlobalShiftPreferenceStore) Find(code string) (*GlobalShiftPreference, bool) {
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

func (c *CachedGlobalShiftPreferenceStore) Save(item *GlobalShiftPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalShiftPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalShiftPreferenceStore) List() []*GlobalShiftPreference {
	return c.Inner.List()
}

func NewCachedGlobalShiftPreferenceStore(inner GlobalShiftPreferenceStore, ttl int, clockValue clock.Clock) GlobalShiftPreferenceStore {
	return &CachedGlobalShiftPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalShiftPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalShiftPreferenceQuery selects global shift preferences. Empty fields match all.
type GlobalShiftPreferenceQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (g *GlobalShiftPreferenceQuery) Matches(item *GlobalShiftPreference) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.BasketSize < g.MinBasketSize {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalShiftPreferenceQuery) Apply(items []*GlobalShiftPreference) []*GlobalShiftPreference {
	matched := collections.Filter(items, func(candidate *GlobalShiftPreference) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalShiftPreferences(store GlobalShiftPreferenceStore, query *GlobalShiftPreferenceQuery) []*GlobalShiftPreference {
	return query.Apply(store.List())
}

// GlobalShiftPreferenceFactor is one step of the global shift preference calculation.
type GlobalShiftPreferenceFactor interface {
	Describe() string
	Adjust(item *GlobalShiftPreference, value float64) float64
}

type TitleGlobalShiftPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ GlobalShiftPreferenceFactor = (*TitleGlobalShiftPreferenceAdjuster)(nil)

func (tgspa *TitleGlobalShiftPreferenceAdjuster) Describe() string {
	return "by title"
}

func (tgspa *TitleGlobalShiftPreferenceAdjuster) Adjust(item *GlobalShiftPreference, value float64) float64 {
	factor, ok := tgspa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedGlobalShiftPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalShiftPreferenceFactor = (*FlaggedGlobalShiftPreferenceAdjuster)(nil)

func (f *FlaggedGlobalShiftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalShiftPreferenceAdjuster) Adjust(item *GlobalShiftPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredGlobalShiftPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalShiftPreferenceFactor = (*TieredGlobalShiftPreferenceAdjuster)(nil)

func (tgspa *TieredGlobalShiftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgspa.Bounds))
}

func (tgspa *TieredGlobalShiftPreferenceAdjuster) Adjust(item *GlobalShiftPreference, value float64) float64 {
	for index := range len(tgspa.Bounds) {
		if value <= tgspa.Bounds[index] && index < len(tgspa.Rates) {
			return value * tgspa.Rates[index]
		}
	}
	return value
}

// GlobalShiftPreferenceEngine runs the global shift preference steps in order and keeps a trace of each.
type GlobalShiftPreferenceEngine struct {
	Steps   []GlobalShiftPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalShiftPreferenceEngine) Compute(item *GlobalShiftPreference) float64 {
	current := item.WeightedLoad()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalShiftPreferenceEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalShiftPreferenceEngine) EvaluateAll(items []*GlobalShiftPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalShiftPreferenceEngine(flagsValue *flags.Registry) *GlobalShiftPreferenceEngine {
	return &GlobalShiftPreferenceEngine{
		Steps: []GlobalShiftPreferenceFactor{
			&TitleGlobalShiftPreferenceAdjuster{
				Factors: map[string]float64{"online": 0.86, "south": 0.72, "central": 1.36},
			},
			&FlaggedGlobalShiftPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "global-shift-preference-capped",
				Percent: 3.7,
			},
			&TieredGlobalShiftPreferenceAdjuster{
				Bounds: []float64{5090.0, 6860.0, 8973.0},
				Rates:  []float64{0.86, 1.01, 0.96},
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 72101.8,
	}
}

func GlobalShiftPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func GlobalShiftPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalShiftPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
