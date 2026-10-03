package template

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

// FacingMilestoneStatus where a facing milestone is in its life cycle.
type FacingMilestoneStatus string

const (
	FacingMilestoneStatusDraft     FacingMilestoneStatus = "draft"
	FacingMilestoneStatusPending   FacingMilestoneStatus = "pending"
	FacingMilestoneStatusActive    FacingMilestoneStatus = "active"
	FacingMilestoneStatusSuspended FacingMilestoneStatus = "suspended"
	FacingMilestoneStatusClosed    FacingMilestoneStatus = "closed"
)

// FacingMilestone is the record of a facing milestone and its current status.
type FacingMilestone struct {
	Code        string
	Title       string
	SKU         string
	Reviewer    string
	Weight      float64
	ExternalRef string
	Approved    bool
	Visible     bool
	Aisle       string
	Limit       int
	Status      FacingMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingMilestone) IsTerminal() bool {
	switch f.Status {
	case FacingMilestoneStatusClosed:
		return true
	}
	return false
}

func (f *FacingMilestone) CanMoveTo(next FacingMilestoneStatus) bool {
	switch f.Status {
	case FacingMilestoneStatusDraft:
		return next == FacingMilestoneStatusPending
	case FacingMilestoneStatusPending:
		switch next {
		case FacingMilestoneStatusActive, FacingMilestoneStatusSuspended:
			return true
		}
		return false
	case FacingMilestoneStatusActive:
		return next == FacingMilestoneStatusClosed
	case FacingMilestoneStatusSuspended:
		switch next {
		case FacingMilestoneStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *FacingMilestone) MoveTo(next FacingMilestoneStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing milestone %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingMilestone) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FacingMilestone) WeightedValue() float64 {
	return math.Round((f.Weight+float64(f.Limit))*100) / 100
}

func (f *FacingMilestone) Copy() *FacingMilestone {
	return &FacingMilestone{
		Code:        f.Code,
		Title:       f.Title,
		SKU:         f.SKU,
		Reviewer:    f.Reviewer,
		Weight:      f.Weight,
		ExternalRef: f.ExternalRef,
		Approved:    f.Approved,
		Visible:     f.Visible,
		Aisle:       f.Aisle,
		Limit:       f.Limit,
		Status:      f.Status,
	}
}

func (f *FacingMilestone) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFacingMilestone starts a facing milestone in status draft.
func NewFacingMilestone(code string, title string) *FacingMilestone {
	return &FacingMilestone{
		Code:        code,
		Title:       title,
		SKU:         "",
		Reviewer:    "",
		Weight:      0.0,
		ExternalRef: "",
		Approved:    false,
		Visible:     false,
		Aisle:       "",
		Limit:       0,
		Status:      FacingMilestoneStatusDraft,
	}
}

// FacingMilestoneStore keeps facing milestones by code.
type FacingMilestoneStore interface {
	Find(code string) (*FacingMilestone, bool)
	Save(item *FacingMilestone)
	Remove(code string) bool
	List() []*FacingMilestone
}

// MemoryFacingMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryFacingMilestoneStore struct {
	Items map[string]*FacingMilestone
	Order []string
}

var _ FacingMilestoneStore = (*MemoryFacingMilestoneStore)(nil)

func (m *MemoryFacingMilestoneStore) Find(code string) (*FacingMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingMilestoneStore) Save(item *FacingMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingMilestoneStore) Remove(code string) bool {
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

func (m *MemoryFacingMilestoneStore) List() []*FacingMilestone {
	out := []*FacingMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingMilestoneStore() FacingMilestoneStore {
	return &MemoryFacingMilestoneStore{Items: map[string]*FacingMilestone{}, Order: []string{}}
}

// CachedFacingMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedFacingMilestoneStore struct {
	Inner  FacingMilestoneStore
	Cache  *cache.TTLCache[*FacingMilestone]
	Hits   int
	Misses int
}

var _ FacingMilestoneStore = (*CachedFacingMilestoneStore)(nil)

func (c *CachedFacingMilestoneStore) Find(code string) (*FacingMilestone, bool) {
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

func (c *CachedFacingMilestoneStore) Save(item *FacingMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingMilestoneStore) List() []*FacingMilestone {
	return c.Inner.List()
}

func NewCachedFacingMilestoneStore(inner FacingMilestoneStore, ttl int, clockValue clock.Clock) FacingMilestoneStore {
	return &CachedFacingMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingMilestone](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingMilestoneQuery selects facing milestones. Empty fields match all.
type FacingMilestoneQuery struct {
	Title     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (f *FacingMilestoneQuery) Matches(item *FacingMilestone) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Weight < f.MinWeight {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingMilestoneQuery) Apply(items []*FacingMilestone) []*FacingMilestone {
	matched := collections.Filter(items, func(candidate *FacingMilestone) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingMilestones(store FacingMilestoneStore, query *FacingMilestoneQuery) []*FacingMilestone {
	return query.Apply(store.List())
}

// FacingMilestoneReport totals of facing milestones by title.
type FacingMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingMilestoneReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingMilestoneReport(title string, items []*FacingMilestone, clockValue clock.Clock) *FacingMilestoneReport {
	groups := collections.GroupBy(items, func(entry *FacingMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingMilestone) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func FacingMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func FacingMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
