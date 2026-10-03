// Package allocation holds the listing quality allocation records of marketplace's listing quality work, and
// the rules, stores, and calculations around them.
package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityAllocationStatus where a listing quality allocation is in its life cycle.
type ListingQualityAllocationStatus string

const (
	ListingQualityAllocationStatusDraft     ListingQualityAllocationStatus = "draft"
	ListingQualityAllocationStatusPending   ListingQualityAllocationStatus = "pending"
	ListingQualityAllocationStatusActive    ListingQualityAllocationStatus = "active"
	ListingQualityAllocationStatusSuspended ListingQualityAllocationStatus = "suspended"
	ListingQualityAllocationStatusClosed    ListingQualityAllocationStatus = "closed"
)

// ListingQualityAllocation is a listing quality allocation. Its code is unique within a tenant.
type ListingQualityAllocation struct {
	Code     string
	Name     string
	SKU      string
	Checksum string
	Maximum  float64
	Score    float64
	Archived bool
	Region   string
	Segment  string
	Notes    string
	Status   ListingQualityAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityAllocation) IsTerminal() bool {
	switch l.Status {
	case ListingQualityAllocationStatusClosed:
		return true
	}
	return false
}

func (l *ListingQualityAllocation) CanMoveTo(next ListingQualityAllocationStatus) bool {
	switch l.Status {
	case ListingQualityAllocationStatusDraft:
		return next == ListingQualityAllocationStatusPending
	case ListingQualityAllocationStatusPending:
		switch next {
		case ListingQualityAllocationStatusSuspended, ListingQualityAllocationStatusClosed:
			return true
		}
		return false
	case ListingQualityAllocationStatusActive:
		switch next {
		case ListingQualityAllocationStatusSuspended, ListingQualityAllocationStatusClosed:
			return true
		}
		return false
	case ListingQualityAllocationStatusSuspended:
		return next == ListingQualityAllocationStatusClosed
	}
	return false
}

func (l *ListingQualityAllocation) MoveTo(next ListingQualityAllocationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality allocation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *ListingQualityAllocation) WeightedValue() float64 {
	return math.Round(l.Maximum*l.Score*100) / 100
}

func (l *ListingQualityAllocation) Copy() *ListingQualityAllocation {
	return &ListingQualityAllocation{
		Code:     l.Code,
		Name:     l.Name,
		SKU:      l.SKU,
		Checksum: l.Checksum,
		Maximum:  l.Maximum,
		Score:    l.Score,
		Archived: l.Archived,
		Region:   l.Region,
		Segment:  l.Segment,
		Notes:    l.Notes,
		Status:   l.Status,
	}
}

func (l *ListingQualityAllocation) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingQualityAllocation starts a listing quality allocation in status draft.
func NewListingQualityAllocation(code string, name string) *ListingQualityAllocation {
	return &ListingQualityAllocation{
		Code:     code,
		Name:     name,
		SKU:      "",
		Checksum: "",
		Maximum:  0.0,
		Score:    0.0,
		Archived: false,
		Region:   "",
		Segment:  "",
		Notes:    "",
		Status:   ListingQualityAllocationStatusDraft,
	}
}

// ListingQualityAllocationStore keeps listing quality allocations by code.
type ListingQualityAllocationStore interface {
	Find(code string) (*ListingQualityAllocation, bool)
	Save(item *ListingQualityAllocation)
	Remove(code string) bool
	List() []*ListingQualityAllocation
}

// MemoryListingQualityAllocationStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityAllocationStore struct {
	Items map[string]*ListingQualityAllocation
	Order []string
}

var _ ListingQualityAllocationStore = (*MemoryListingQualityAllocationStore)(nil)

func (m *MemoryListingQualityAllocationStore) Find(code string) (*ListingQualityAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityAllocationStore) Save(item *ListingQualityAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityAllocationStore) Remove(code string) bool {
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

func (m *MemoryListingQualityAllocationStore) List() []*ListingQualityAllocation {
	out := []*ListingQualityAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityAllocationStore() ListingQualityAllocationStore {
	return &MemoryListingQualityAllocationStore{
		Items: map[string]*ListingQualityAllocation{},
		Order: []string{},
	}
}

// CachedListingQualityAllocationStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityAllocationStore struct {
	Inner  ListingQualityAllocationStore
	Cache  *cache.TTLCache[*ListingQualityAllocation]
	Hits   int
	Misses int
}

var _ ListingQualityAllocationStore = (*CachedListingQualityAllocationStore)(nil)

func (c *CachedListingQualityAllocationStore) Find(code string) (*ListingQualityAllocation, bool) {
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

func (c *CachedListingQualityAllocationStore) Save(item *ListingQualityAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityAllocationStore) List() []*ListingQualityAllocation {
	return c.Inner.List()
}

func NewCachedListingQualityAllocationStore(inner ListingQualityAllocationStore, ttl int, clockValue clock.Clock) ListingQualityAllocationStore {
	return &CachedListingQualityAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityAllocationQuery selects listing quality allocations. Empty fields match all.
type ListingQualityAllocationQuery struct {
	Region     string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (l *ListingQualityAllocationQuery) Matches(item *ListingQualityAllocation) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Maximum < l.MinMaximum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityAllocationQuery) Apply(items []*ListingQualityAllocation) []*ListingQualityAllocation {
	matched := collections.Filter(items, func(candidate *ListingQualityAllocation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityAllocations(store ListingQualityAllocationStore, query *ListingQualityAllocationQuery) []*ListingQualityAllocation {
	return query.Apply(store.List())
}

// ListingQualityAllocationReport totals of listing quality allocations by region.
type ListingQualityAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityAllocationReport) Render() string {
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

func BuildListingQualityAllocationReport(title string, items []*ListingQualityAllocation, clockValue clock.Clock) *ListingQualityAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &ListingQualityAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeListingQualityAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ListingQualityAllocationBudgetFit counts how many amounts fit in a budget of 78302.0, in order.
func ListingQualityAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78302.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
