package agreement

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

// DefaultShiftMilestoneStatus where a default shift milestone is in its life cycle.
type DefaultShiftMilestoneStatus string

const (
	DefaultShiftMilestoneStatusIdle     DefaultShiftMilestoneStatus = "idle"
	DefaultShiftMilestoneStatusWarming  DefaultShiftMilestoneStatus = "warming"
	DefaultShiftMilestoneStatusReady    DefaultShiftMilestoneStatus = "ready"
	DefaultShiftMilestoneStatusDraining DefaultShiftMilestoneStatus = "draining"
	DefaultShiftMilestoneStatusStopped  DefaultShiftMilestoneStatus = "stopped"
)

// DefaultShiftMilestone is a default shift milestone. Its code is unique within a tenant.
type DefaultShiftMilestone struct {
	Code       string
	Title      string
	FloorValue float64
	PackSize   int
	Revision   int
	Label      string
	Status     DefaultShiftMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultShiftMilestone) IsTerminal() bool {
	switch d.Status {
	case DefaultShiftMilestoneStatusStopped:
		return true
	}
	return false
}

func (d *DefaultShiftMilestone) CanMoveTo(next DefaultShiftMilestoneStatus) bool {
	switch d.Status {
	case DefaultShiftMilestoneStatusIdle:
		switch next {
		case DefaultShiftMilestoneStatusReady, DefaultShiftMilestoneStatusStopped:
			return true
		}
		return false
	case DefaultShiftMilestoneStatusWarming:
		switch next {
		case DefaultShiftMilestoneStatusDraining, DefaultShiftMilestoneStatusStopped:
			return true
		}
		return false
	case DefaultShiftMilestoneStatusReady:
		return next == DefaultShiftMilestoneStatusDraining
	case DefaultShiftMilestoneStatusDraining:
		return next == DefaultShiftMilestoneStatusStopped
	}
	return false
}

func (d *DefaultShiftMilestone) MoveTo(next DefaultShiftMilestoneStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default shift milestone %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DefaultShiftMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DefaultShiftMilestone) AdjustedExposure() float64 {
	return math.Round((float64(d.Revision)+d.FloorValue)*100) / 100
}

func (d *DefaultShiftMilestone) Copy() *DefaultShiftMilestone {
	return &DefaultShiftMilestone{
		Code:       d.Code,
		Title:      d.Title,
		FloorValue: d.FloorValue,
		PackSize:   d.PackSize,
		Revision:   d.Revision,
		Label:      d.Label,
		Status:     d.Status,
	}
}

func (d *DefaultShiftMilestone) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultShiftMilestone starts a default shift milestone in status idle.
func NewDefaultShiftMilestone(code string, title string) *DefaultShiftMilestone {
	return &DefaultShiftMilestone{
		Code:       code,
		Title:      title,
		FloorValue: 0.0,
		PackSize:   0,
		Revision:   0,
		Label:      "",
		Status:     DefaultShiftMilestoneStatusIdle,
	}
}

// DefaultShiftMilestoneStore keeps default shift milestones by code.
type DefaultShiftMilestoneStore interface {
	Find(code string) (*DefaultShiftMilestone, bool)
	Save(item *DefaultShiftMilestone)
	Remove(code string) bool
	List() []*DefaultShiftMilestone
}

// MemoryDefaultShiftMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryDefaultShiftMilestoneStore struct {
	Items map[string]*DefaultShiftMilestone
	Order []string
}

var _ DefaultShiftMilestoneStore = (*MemoryDefaultShiftMilestoneStore)(nil)

func (m *MemoryDefaultShiftMilestoneStore) Find(code string) (*DefaultShiftMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultShiftMilestoneStore) Save(item *DefaultShiftMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultShiftMilestoneStore) Remove(code string) bool {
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

func (m *MemoryDefaultShiftMilestoneStore) List() []*DefaultShiftMilestone {
	out := []*DefaultShiftMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultShiftMilestoneStore() DefaultShiftMilestoneStore {
	return &MemoryDefaultShiftMilestoneStore{Items: map[string]*DefaultShiftMilestone{}, Order: []string{}}
}

// CachedDefaultShiftMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedDefaultShiftMilestoneStore struct {
	Inner  DefaultShiftMilestoneStore
	Cache  *cache.TTLCache[*DefaultShiftMilestone]
	Hits   int
	Misses int
}

var _ DefaultShiftMilestoneStore = (*CachedDefaultShiftMilestoneStore)(nil)

func (c *CachedDefaultShiftMilestoneStore) Find(code string) (*DefaultShiftMilestone, bool) {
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

func (c *CachedDefaultShiftMilestoneStore) Save(item *DefaultShiftMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultShiftMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultShiftMilestoneStore) List() []*DefaultShiftMilestone {
	return c.Inner.List()
}

func NewCachedDefaultShiftMilestoneStore(inner DefaultShiftMilestoneStore, ttl int, clockValue clock.Clock) DefaultShiftMilestoneStore {
	return &CachedDefaultShiftMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultShiftMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultShiftMilestoneQuery selects default shift milestones. Empty fields match all.
type DefaultShiftMilestoneQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (d *DefaultShiftMilestoneQuery) Matches(item *DefaultShiftMilestone) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.FloorValue < d.MinFloorValue {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultShiftMilestoneQuery) Apply(items []*DefaultShiftMilestone) []*DefaultShiftMilestone {
	matched := collections.Filter(items, func(candidate *DefaultShiftMilestone) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultShiftMilestones(store DefaultShiftMilestoneStore, query *DefaultShiftMilestoneQuery) []*DefaultShiftMilestone {
	return query.Apply(store.List())
}

// DefaultShiftMilestoneReport totals of default shift milestones by title.
type DefaultShiftMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultShiftMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultShiftMilestoneReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultShiftMilestoneReport(title string, items []*DefaultShiftMilestone, clockValue clock.Clock) *DefaultShiftMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &DefaultShiftMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultShiftMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func DefaultShiftMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DefaultShiftMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
