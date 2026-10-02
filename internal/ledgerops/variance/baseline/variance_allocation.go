package baseline

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceAllocationStatus where a variance allocation is in its life cycle.
type VarianceAllocationStatus string

const (
	VarianceAllocationStatusIdle     VarianceAllocationStatus = "idle"
	VarianceAllocationStatusWarming  VarianceAllocationStatus = "warming"
	VarianceAllocationStatusReady    VarianceAllocationStatus = "ready"
	VarianceAllocationStatusDraining VarianceAllocationStatus = "draining"
	VarianceAllocationStatusStopped  VarianceAllocationStatus = "stopped"
)

// VarianceAllocation is the record of a variance allocation and its current status.
type VarianceAllocation struct {
	Code   string
	Name   string
	Notes  string
	Source string
	Limit  int
	Status VarianceAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceAllocation) IsTerminal() bool {
	switch v.Status {
	case VarianceAllocationStatusStopped:
		return true
	}
	return false
}

func (v *VarianceAllocation) CanMoveTo(next VarianceAllocationStatus) bool {
	switch v.Status {
	case VarianceAllocationStatusIdle:
		return next == VarianceAllocationStatusWarming || next == VarianceAllocationStatusDraining
	case VarianceAllocationStatusWarming:
		return next == VarianceAllocationStatusDraining || next == VarianceAllocationStatusStopped
	case VarianceAllocationStatusReady:
		return next == VarianceAllocationStatusDraining || next == VarianceAllocationStatusStopped
	case VarianceAllocationStatusDraining:
		return next == VarianceAllocationStatusStopped
	}
	return false
}

func (v *VarianceAllocation) MoveTo(next VarianceAllocationStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance allocation %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceAllocation) Label() string {
	return fmt.Sprintf("%v %v", "variance allocation", v.Code)
}

func (v *VarianceAllocation) MeasuredValue() float64 {
	return float64(v.Limit)
}

func (v *VarianceAllocation) Copy() *VarianceAllocation {
	return &VarianceAllocation{
		Code:   v.Code,
		Name:   v.Name,
		Notes:  v.Notes,
		Source: v.Source,
		Limit:  v.Limit,
		Status: v.Status,
	}
}

func (v *VarianceAllocation) GroupKey() string {
	return text.Normalize(v.Source)
}

// NewVarianceAllocation starts a variance allocation in status idle.
func NewVarianceAllocation(code string, name string) *VarianceAllocation {
	return &VarianceAllocation{
		Code:   code,
		Name:   name,
		Notes:  "",
		Source: "",
		Limit:  0,
		Status: VarianceAllocationStatusIdle,
	}
}

// VarianceAllocationStore keeps variance allocations by code.
type VarianceAllocationStore interface {
	Find(code string) (*VarianceAllocation, bool)
	Save(item *VarianceAllocation)
	Remove(code string) bool
	List() []*VarianceAllocation
}

// MemoryVarianceAllocationStore keeps records in memory, in the order they were first saved.
type MemoryVarianceAllocationStore struct {
	Items map[string]*VarianceAllocation
	Order []string
}

var _ VarianceAllocationStore = (*MemoryVarianceAllocationStore)(nil)

func (m *MemoryVarianceAllocationStore) Find(code string) (*VarianceAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceAllocationStore) Save(item *VarianceAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceAllocationStore) Remove(code string) bool {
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

func (m *MemoryVarianceAllocationStore) List() []*VarianceAllocation {
	out := []*VarianceAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceAllocationStore() VarianceAllocationStore {
	return &MemoryVarianceAllocationStore{Items: map[string]*VarianceAllocation{}, Order: []string{}}
}

// CachedVarianceAllocationStore serves reads from a short-lived cache in front of another store.
type CachedVarianceAllocationStore struct {
	Inner  VarianceAllocationStore
	Cache  *cache.TTLCache[*VarianceAllocation]
	Hits   int
	Misses int
}

var _ VarianceAllocationStore = (*CachedVarianceAllocationStore)(nil)

func (c *CachedVarianceAllocationStore) Find(code string) (*VarianceAllocation, bool) {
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

func (c *CachedVarianceAllocationStore) Save(item *VarianceAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceAllocationStore) List() []*VarianceAllocation {
	return c.Inner.List()
}

func NewCachedVarianceAllocationStore(inner VarianceAllocationStore, ttl int, clockValue clock.Clock) VarianceAllocationStore {
	return &CachedVarianceAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceAllocationQuery selects variance allocations. Empty fields match all.
type VarianceAllocationQuery struct {
	Source   string
	MinLimit int
	Statuses []string
	Limit    int
}

func (v *VarianceAllocationQuery) Matches(item *VarianceAllocation) bool {
	if v.Source != "" && text.Normalize(item.Source) != text.Normalize(v.Source) {
		return false
	}
	if item.Limit < v.MinLimit {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceAllocationQuery) Apply(items []*VarianceAllocation) []*VarianceAllocation {
	matched := collections.Filter(items, func(candidate *VarianceAllocation) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceAllocations(store VarianceAllocationStore, query *VarianceAllocationQuery) []*VarianceAllocation {
	return query.Apply(store.List())
}

// VarianceAllocationReport totals of variance allocations by source.
type VarianceAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceAllocationReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceAllocationReport(title string, items []*VarianceAllocation, clockValue clock.Clock) *VarianceAllocationReport {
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
	return &VarianceAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeVarianceAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeVarianceAllocation runs the default retry policy against a probe that succeeds late.
func ProbeVarianceAllocation() int {
	policy := retry.DefaultPolicy("variance-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// VarianceAllocationBudgetFit counts how many amounts fit in a budget of 69688.0, in order.
func VarianceAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69688.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
