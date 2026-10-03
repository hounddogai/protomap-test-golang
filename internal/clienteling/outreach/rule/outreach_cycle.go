package rule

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

// OutreachCycleStatus where a outreach cycle is in its life cycle.
type OutreachCycleStatus string

const (
	OutreachCycleStatusNew     OutreachCycleStatus = "new"
	OutreachCycleStatusQueued  OutreachCycleStatus = "queued"
	OutreachCycleStatusRunning OutreachCycleStatus = "running"
	OutreachCycleStatusDone    OutreachCycleStatus = "done"
	OutreachCycleStatusFailed  OutreachCycleStatus = "failed"
)

// OutreachCycle is the record of a outreach cycle and its current status.
type OutreachCycle struct {
	Code     string
	Title    string
	Ceiling  float64
	Cost     float64
	Sequence int
	Timezone string
	Aisle    string
	Status   OutreachCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachCycle) IsTerminal() bool {
	switch o.Status {
	case OutreachCycleStatusFailed:
		return true
	}
	return false
}

func (o *OutreachCycle) CanMoveTo(next OutreachCycleStatus) bool {
	switch o.Status {
	case OutreachCycleStatusNew:
		switch next {
		case OutreachCycleStatusFailed:
			return true
		}
		return false
	case OutreachCycleStatusQueued:
		return next == OutreachCycleStatusDone
	case OutreachCycleStatusRunning:
		return next == OutreachCycleStatusFailed
	case OutreachCycleStatusDone:
		return next == OutreachCycleStatusFailed
	}
	return false
}

func (o *OutreachCycle) MoveTo(next OutreachCycleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach cycle %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachCycle) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Title)
}

func (o *OutreachCycle) WeightedTotal() float64 {
	return math.Round((float64(o.Sequence)-o.Cost)*100) / 100
}

func (o *OutreachCycle) Copy() *OutreachCycle {
	return &OutreachCycle{
		Code:     o.Code,
		Title:    o.Title,
		Ceiling:  o.Ceiling,
		Cost:     o.Cost,
		Sequence: o.Sequence,
		Timezone: o.Timezone,
		Aisle:    o.Aisle,
		Status:   o.Status,
	}
}

func (o *OutreachCycle) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOutreachCycle starts a outreach cycle in status new.
func NewOutreachCycle(code string, title string) *OutreachCycle {
	return &OutreachCycle{
		Code:     code,
		Title:    title,
		Ceiling:  0.0,
		Cost:     0.0,
		Sequence: 0,
		Timezone: "",
		Aisle:    "",
		Status:   OutreachCycleStatusNew,
	}
}

// OutreachCycleStore keeps outreach cycles by code.
type OutreachCycleStore interface {
	Find(code string) (*OutreachCycle, bool)
	Save(item *OutreachCycle)
	Remove(code string) bool
	List() []*OutreachCycle
}

// MemoryOutreachCycleStore keeps records in memory, in the order they were first saved.
type MemoryOutreachCycleStore struct {
	Items map[string]*OutreachCycle
	Order []string
}

var _ OutreachCycleStore = (*MemoryOutreachCycleStore)(nil)

func (m *MemoryOutreachCycleStore) Find(code string) (*OutreachCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachCycleStore) Save(item *OutreachCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachCycleStore) Remove(code string) bool {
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

func (m *MemoryOutreachCycleStore) List() []*OutreachCycle {
	out := []*OutreachCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachCycleStore() OutreachCycleStore {
	return &MemoryOutreachCycleStore{Items: map[string]*OutreachCycle{}, Order: []string{}}
}

// CachedOutreachCycleStore serves reads from a short-lived cache in front of another store.
type CachedOutreachCycleStore struct {
	Inner  OutreachCycleStore
	Cache  *cache.TTLCache[*OutreachCycle]
	Hits   int
	Misses int
}

var _ OutreachCycleStore = (*CachedOutreachCycleStore)(nil)

func (c *CachedOutreachCycleStore) Find(code string) (*OutreachCycle, bool) {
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

func (c *CachedOutreachCycleStore) Save(item *OutreachCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachCycleStore) List() []*OutreachCycle {
	return c.Inner.List()
}

func NewCachedOutreachCycleStore(inner OutreachCycleStore, ttl int, clockValue clock.Clock) OutreachCycleStore {
	return &CachedOutreachCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachCycleQuery selects outreach cycles. Empty fields match all.
type OutreachCycleQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (o *OutreachCycleQuery) Matches(item *OutreachCycle) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Cost < o.MinCost {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachCycleQuery) Apply(items []*OutreachCycle) []*OutreachCycle {
	matched := collections.Filter(items, func(candidate *OutreachCycle) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachCycles(store OutreachCycleStore, query *OutreachCycleQuery) []*OutreachCycle {
	return query.Apply(store.List())
}

// OutreachCycleFactor is one step of the outreach cycle calculation.
type OutreachCycleFactor interface {
	Describe() string
	Adjust(item *OutreachCycle, value float64) float64
}

type MinimumOutreachCycleAdjuster struct {
	Minimum float64
}

var _ OutreachCycleFactor = (*MinimumOutreachCycleAdjuster)(nil)

func (m *MinimumOutreachCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachCycleAdjuster) Adjust(item *OutreachCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OutreachCycleCeilingOffsetAdjuster struct {
	Weight float64
}

var _ OutreachCycleFactor = (*OutreachCycleCeilingOffsetAdjuster)(nil)

func (o *OutreachCycleCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", o.Weight)
}

func (o *OutreachCycleCeilingOffsetAdjuster) Adjust(item *OutreachCycle, value float64) float64 {
	return value + item.Ceiling*o.Weight
}

type TieredOutreachCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachCycleFactor = (*TieredOutreachCycleAdjuster)(nil)

func (toca *TieredOutreachCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toca.Bounds))
}

func (toca *TieredOutreachCycleAdjuster) Adjust(item *OutreachCycle, value float64) float64 {
	for index := range len(toca.Bounds) {
		if value <= toca.Bounds[index] && index < len(toca.Rates) {
			return value * toca.Rates[index]
		}
	}
	return value
}

type TitleOutreachCycleAdjuster struct {
	Factors map[string]float64
}

var _ OutreachCycleFactor = (*TitleOutreachCycleAdjuster)(nil)

func (toca *TitleOutreachCycleAdjuster) Describe() string {
	return "by title"
}

func (toca *TitleOutreachCycleAdjuster) Adjust(item *OutreachCycle, value float64) float64 {
	factor, ok := toca.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedOutreachCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachCycleFactor = (*FlaggedOutreachCycleAdjuster)(nil)

func (f *FlaggedOutreachCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachCycleAdjuster) Adjust(item *OutreachCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OutreachCycleEngine runs the outreach cycle steps in order and keeps a trace of each.
type OutreachCycleEngine struct {
	Steps   []OutreachCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachCycleEngine) Evaluate(item *OutreachCycle) float64 {
	current := item.WeightedTotal()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachCycleEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachCycleEngine) EvaluateAll(items []*OutreachCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOutreachCycleEngine(flagsValue *flags.Registry) *OutreachCycleEngine {
	return &OutreachCycleEngine{
		Steps: []OutreachCycleFactor{
			&MinimumOutreachCycleAdjuster{Minimum: 17.5},
			&OutreachCycleCeilingOffsetAdjuster{Weight: 1.12},
			&TieredOutreachCycleAdjuster{Bounds: []float64{5597.0, 8615.0}, Rates: []float64{0.96, 1.05}},
			&TitleOutreachCycleAdjuster{Factors: map[string]float64{"online": 0.97, "east": 1.18}},
			&FlaggedOutreachCycleAdjuster{Flags: flagsValue, Flag: "outreach-cycle-regional", Percent: -6.2},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 32186.3,
	}
}

// OutreachCycleReport totals of outreach cycles by title.
type OutreachCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachCycleReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachCycleReport(title string, items []*OutreachCycle, clockValue clock.Clock) *OutreachCycleReport {
	groups := collections.GroupBy(items, func(entry *OutreachCycle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachCycle) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeOutreachCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// OutreachCycleBudgetFit counts how many amounts fit in a budget of 84918.0, in order.
func OutreachCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84918.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyOutreachCycle names the band a outreach cycle score falls in.
func ClassifyOutreachCycle(score float64) string {
	if score < 29.7 {
		return "critical"
	}
	if score < 58.7 {
		return "low"
	}
	if score < 96.9 {
		return "minimal"
	}
	return "high"
}
