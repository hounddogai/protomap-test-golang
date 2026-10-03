package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveClearanceAllocationStatus where a adaptive clearance allocation is in its life cycle.
type AdaptiveClearanceAllocationStatus string

const (
	AdaptiveClearanceAllocationStatusProposed  AdaptiveClearanceAllocationStatus = "proposed"
	AdaptiveClearanceAllocationStatusApproved  AdaptiveClearanceAllocationStatus = "approved"
	AdaptiveClearanceAllocationStatusRejected  AdaptiveClearanceAllocationStatus = "rejected"
	AdaptiveClearanceAllocationStatusWithdrawn AdaptiveClearanceAllocationStatus = "withdrawn"
)

// AdaptiveClearanceAllocation is a adaptive clearance allocation. Its code is unique within a tenant.
type AdaptiveClearanceAllocation struct {
	Code      string
	Title     string
	Checksum  string
	Pinned    bool
	Priority  int
	Channel   string
	Aisle     string
	OwnerID   string
	BatchSize int
	Score     float64
	Status    AdaptiveClearanceAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveClearanceAllocation) IsTerminal() bool {
	switch a.Status {
	case AdaptiveClearanceAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptiveClearanceAllocation) CanMoveTo(next AdaptiveClearanceAllocationStatus) bool {
	switch a.Status {
	case AdaptiveClearanceAllocationStatusProposed:
		switch next {
		case AdaptiveClearanceAllocationStatusWithdrawn:
			return true
		}
		return false
	case AdaptiveClearanceAllocationStatusApproved:
		switch next {
		case AdaptiveClearanceAllocationStatusRejected, AdaptiveClearanceAllocationStatusWithdrawn:
			return true
		}
		return false
	case AdaptiveClearanceAllocationStatusRejected:
		switch next {
		case AdaptiveClearanceAllocationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveClearanceAllocation) MoveTo(next AdaptiveClearanceAllocationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive clearance allocation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveClearanceAllocation) Label() string {
	return fmt.Sprintf("%v %v", "adaptive clearance allocation", a.Code)
}

func (a *AdaptiveClearanceAllocation) EffectiveExposure() float64 {
	return math.Round(a.Score*float64(a.Priority)*100) / 100
}

func (a *AdaptiveClearanceAllocation) Copy() *AdaptiveClearanceAllocation {
	return &AdaptiveClearanceAllocation{
		Code:      a.Code,
		Title:     a.Title,
		Checksum:  a.Checksum,
		Pinned:    a.Pinned,
		Priority:  a.Priority,
		Channel:   a.Channel,
		Aisle:     a.Aisle,
		OwnerID:   a.OwnerID,
		BatchSize: a.BatchSize,
		Score:     a.Score,
		Status:    a.Status,
	}
}

func (a *AdaptiveClearanceAllocation) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAdaptiveClearanceAllocation starts a adaptive clearance allocation in status proposed.
func NewAdaptiveClearanceAllocation(code string, title string) *AdaptiveClearanceAllocation {
	return &AdaptiveClearanceAllocation{
		Code:      code,
		Title:     title,
		Checksum:  "",
		Pinned:    false,
		Priority:  0,
		Channel:   "",
		Aisle:     "",
		OwnerID:   "",
		BatchSize: 0,
		Score:     0.0,
		Status:    AdaptiveClearanceAllocationStatusProposed,
	}
}

// AdaptiveClearanceAllocationStore keeps adaptive clearance allocations by code.
type AdaptiveClearanceAllocationStore interface {
	Find(code string) (*AdaptiveClearanceAllocation, bool)
	Save(item *AdaptiveClearanceAllocation)
	Remove(code string) bool
	List() []*AdaptiveClearanceAllocation
}

// MemoryAdaptiveClearanceAllocationStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveClearanceAllocationStore struct {
	Items map[string]*AdaptiveClearanceAllocation
	Order []string
}

var _ AdaptiveClearanceAllocationStore = (*MemoryAdaptiveClearanceAllocationStore)(nil)

func (m *MemoryAdaptiveClearanceAllocationStore) Find(code string) (*AdaptiveClearanceAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveClearanceAllocationStore) Save(item *AdaptiveClearanceAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveClearanceAllocationStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveClearanceAllocationStore) List() []*AdaptiveClearanceAllocation {
	out := []*AdaptiveClearanceAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveClearanceAllocationStore() AdaptiveClearanceAllocationStore {
	return &MemoryAdaptiveClearanceAllocationStore{
		Items: map[string]*AdaptiveClearanceAllocation{},
		Order: []string{},
	}
}

// CachedAdaptiveClearanceAllocationStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveClearanceAllocationStore struct {
	Inner  AdaptiveClearanceAllocationStore
	Cache  *cache.TTLCache[*AdaptiveClearanceAllocation]
	Hits   int
	Misses int
}

var _ AdaptiveClearanceAllocationStore = (*CachedAdaptiveClearanceAllocationStore)(nil)

func (c *CachedAdaptiveClearanceAllocationStore) Find(code string) (*AdaptiveClearanceAllocation, bool) {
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

func (c *CachedAdaptiveClearanceAllocationStore) Save(item *AdaptiveClearanceAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveClearanceAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveClearanceAllocationStore) List() []*AdaptiveClearanceAllocation {
	return c.Inner.List()
}

func NewCachedAdaptiveClearanceAllocationStore(inner AdaptiveClearanceAllocationStore, ttl int, clockValue clock.Clock) AdaptiveClearanceAllocationStore {
	return &CachedAdaptiveClearanceAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveClearanceAllocation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveClearanceAllocationQuery selects adaptive clearance allocations. Empty fields match all.
type AdaptiveClearanceAllocationQuery struct {
	Channel     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveClearanceAllocationQuery) Matches(item *AdaptiveClearanceAllocation) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.Priority < a.MinPriority {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveClearanceAllocationQuery) Apply(items []*AdaptiveClearanceAllocation) []*AdaptiveClearanceAllocation {
	matched := collections.Filter(items, func(candidate *AdaptiveClearanceAllocation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveClearanceAllocations(store AdaptiveClearanceAllocationStore, query *AdaptiveClearanceAllocationQuery) []*AdaptiveClearanceAllocation {
	return query.Apply(store.List())
}

// AdaptiveClearanceAllocationStep is one step of the adaptive clearance allocation calculation.
type AdaptiveClearanceAllocationStep interface {
	Describe() string
	Adjust(item *AdaptiveClearanceAllocation, value float64) float64
}

type CapAdaptiveClearanceAllocationAdjuster struct {
	Cap float64
}

var _ AdaptiveClearanceAllocationStep = (*CapAdaptiveClearanceAllocationAdjuster)(nil)

func (c *CapAdaptiveClearanceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveClearanceAllocationAdjuster) Adjust(item *AdaptiveClearanceAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAdaptiveClearanceAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveClearanceAllocationStep = (*TieredAdaptiveClearanceAllocationAdjuster)(nil)

func (tacaa *TieredAdaptiveClearanceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tacaa.Bounds))
}

func (tacaa *TieredAdaptiveClearanceAllocationAdjuster) Adjust(item *AdaptiveClearanceAllocation, value float64) float64 {
	for index := range len(tacaa.Bounds) {
		if value <= tacaa.Bounds[index] && index < len(tacaa.Rates) {
			return value * tacaa.Rates[index]
		}
	}
	return value
}

type ChannelAdaptiveClearanceAllocationAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveClearanceAllocationStep = (*ChannelAdaptiveClearanceAllocationAdjuster)(nil)

func (c *ChannelAdaptiveClearanceAllocationAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelAdaptiveClearanceAllocationAdjuster) Adjust(item *AdaptiveClearanceAllocation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AdaptiveClearanceAllocationEngine runs the adaptive clearance allocation steps in order and keeps a trace
// of each.
type AdaptiveClearanceAllocationEngine struct {
	Steps   []AdaptiveClearanceAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveClearanceAllocationEngine) Evaluate(item *AdaptiveClearanceAllocation) float64 {
	current := item.EffectiveExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveClearanceAllocationEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveClearanceAllocationEngine) EvaluateAll(items []*AdaptiveClearanceAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptiveClearanceAllocationEngine() *AdaptiveClearanceAllocationEngine {
	return &AdaptiveClearanceAllocationEngine{
		Steps: []AdaptiveClearanceAllocationStep{
			&CapAdaptiveClearanceAllocationAdjuster{Cap: 15912.0},
			&TieredAdaptiveClearanceAllocationAdjuster{
				Bounds: []float64{4907.0, 6263.0, 9533.0},
				Rates:  []float64{1.16, 0.82, 1.2},
			},
			&ChannelAdaptiveClearanceAllocationAdjuster{
				Factors: map[string]float64{"west": 1.12, "central": 0.85, "north": 0.85},
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 51370.7,
	}
}

// AdaptiveClearanceAllocationReport totals of adaptive clearance allocations by channel.
type AdaptiveClearanceAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveClearanceAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveClearanceAllocationReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveClearanceAllocationReport(title string, items []*AdaptiveClearanceAllocation, clockValue clock.Clock) *AdaptiveClearanceAllocationReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveClearanceAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveClearanceAllocation) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveClearanceAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeAdaptiveClearanceAllocation runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveClearanceAllocation() int {
	policy := retry.DefaultPolicy("adaptive-clearance-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AdaptiveClearanceAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func AdaptiveClearanceAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
