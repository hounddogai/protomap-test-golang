package overrideitem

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

// DefaultAttributionSnapshotStatus where a default attribution snapshot is in its life cycle.
type DefaultAttributionSnapshotStatus string

const (
	DefaultAttributionSnapshotStatusNew     DefaultAttributionSnapshotStatus = "new"
	DefaultAttributionSnapshotStatusQueued  DefaultAttributionSnapshotStatus = "queued"
	DefaultAttributionSnapshotStatusRunning DefaultAttributionSnapshotStatus = "running"
	DefaultAttributionSnapshotStatusDone    DefaultAttributionSnapshotStatus = "done"
	DefaultAttributionSnapshotStatusFailed  DefaultAttributionSnapshotStatus = "failed"
)

// DefaultAttributionSnapshot is one default attribution snapshot, with what the planners need to act on it.
type DefaultAttributionSnapshot struct {
	Code       string
	Label      string
	Phone      string
	OwnerID    string
	Region     string
	Capacity   int
	MarginRate float64
	Minimum    float64
	Priority   int
	Category   string
	Status     DefaultAttributionSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultAttributionSnapshot) IsTerminal() bool {
	switch d.Status {
	case DefaultAttributionSnapshotStatusFailed:
		return true
	}
	return false
}

func (d *DefaultAttributionSnapshot) CanMoveTo(next DefaultAttributionSnapshotStatus) bool {
	switch d.Status {
	case DefaultAttributionSnapshotStatusNew:
		switch next {
		case DefaultAttributionSnapshotStatusQueued:
			return true
		}
		return false
	case DefaultAttributionSnapshotStatusQueued:
		switch next {
		case DefaultAttributionSnapshotStatusDone, DefaultAttributionSnapshotStatusFailed:
			return true
		}
		return false
	case DefaultAttributionSnapshotStatusRunning:
		return next == DefaultAttributionSnapshotStatusFailed
	case DefaultAttributionSnapshotStatusDone:
		switch next {
		case DefaultAttributionSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultAttributionSnapshot) MoveTo(next DefaultAttributionSnapshotStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default attribution snapshot %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultAttributionSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DefaultAttributionSnapshot) ProjectedVolume() float64 {
	return math.Round(float64(d.Priority)*d.MarginRate*100) / 100
}

func (d *DefaultAttributionSnapshot) Copy() *DefaultAttributionSnapshot {
	return &DefaultAttributionSnapshot{
		Code:       d.Code,
		Label:      d.Label,
		Phone:      d.Phone,
		OwnerID:    d.OwnerID,
		Region:     d.Region,
		Capacity:   d.Capacity,
		MarginRate: d.MarginRate,
		Minimum:    d.Minimum,
		Priority:   d.Priority,
		Category:   d.Category,
		Status:     d.Status,
	}
}

func (d *DefaultAttributionSnapshot) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDefaultAttributionSnapshot starts a default attribution snapshot in status new.
func NewDefaultAttributionSnapshot(code string, label string) *DefaultAttributionSnapshot {
	return &DefaultAttributionSnapshot{
		Code:       code,
		Label:      label,
		Phone:      "",
		OwnerID:    "",
		Region:     "",
		Capacity:   0,
		MarginRate: 0.0,
		Minimum:    0.0,
		Priority:   0,
		Category:   "",
		Status:     DefaultAttributionSnapshotStatusNew,
	}
}

// DefaultAttributionSnapshotStore keeps default attribution snapshots by code.
type DefaultAttributionSnapshotStore interface {
	Find(code string) (*DefaultAttributionSnapshot, bool)
	Save(item *DefaultAttributionSnapshot)
	Remove(code string) bool
	List() []*DefaultAttributionSnapshot
}

// MemoryDefaultAttributionSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryDefaultAttributionSnapshotStore struct {
	Items map[string]*DefaultAttributionSnapshot
	Order []string
}

var _ DefaultAttributionSnapshotStore = (*MemoryDefaultAttributionSnapshotStore)(nil)

func (m *MemoryDefaultAttributionSnapshotStore) Find(code string) (*DefaultAttributionSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultAttributionSnapshotStore) Save(item *DefaultAttributionSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultAttributionSnapshotStore) Remove(code string) bool {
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

func (m *MemoryDefaultAttributionSnapshotStore) List() []*DefaultAttributionSnapshot {
	out := []*DefaultAttributionSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultAttributionSnapshotStore() DefaultAttributionSnapshotStore {
	return &MemoryDefaultAttributionSnapshotStore{
		Items: map[string]*DefaultAttributionSnapshot{},
		Order: []string{},
	}
}

// CachedDefaultAttributionSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedDefaultAttributionSnapshotStore struct {
	Inner  DefaultAttributionSnapshotStore
	Cache  *cache.TTLCache[*DefaultAttributionSnapshot]
	Hits   int
	Misses int
}

var _ DefaultAttributionSnapshotStore = (*CachedDefaultAttributionSnapshotStore)(nil)

func (c *CachedDefaultAttributionSnapshotStore) Find(code string) (*DefaultAttributionSnapshot, bool) {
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

func (c *CachedDefaultAttributionSnapshotStore) Save(item *DefaultAttributionSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultAttributionSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultAttributionSnapshotStore) List() []*DefaultAttributionSnapshot {
	return c.Inner.List()
}

func NewCachedDefaultAttributionSnapshotStore(inner DefaultAttributionSnapshotStore, ttl int, clockValue clock.Clock) DefaultAttributionSnapshotStore {
	return &CachedDefaultAttributionSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultAttributionSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultAttributionSnapshotQuery selects default attribution snapshots. Empty fields match all.
type DefaultAttributionSnapshotQuery struct {
	Region     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (d *DefaultAttributionSnapshotQuery) Matches(item *DefaultAttributionSnapshot) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.Minimum < d.MinMinimum {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultAttributionSnapshotQuery) Apply(items []*DefaultAttributionSnapshot) []*DefaultAttributionSnapshot {
	matched := collections.Filter(items, func(candidate *DefaultAttributionSnapshot) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultAttributionSnapshots(store DefaultAttributionSnapshotStore, query *DefaultAttributionSnapshotQuery) []*DefaultAttributionSnapshot {
	return query.Apply(store.List())
}

// DefaultAttributionSnapshotReport totals of default attribution snapshots by region.
type DefaultAttributionSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultAttributionSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultAttributionSnapshotReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"region", "count", "total", "share"})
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

func BuildDefaultAttributionSnapshotReport(title string, items []*DefaultAttributionSnapshot, clockValue clock.Clock) *DefaultAttributionSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &DefaultAttributionSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeDefaultAttributionSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeDefaultAttributionSnapshot() int {
	policy := retry.DefaultPolicy("default-attribution-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DefaultAttributionSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyDefaultAttributionSnapshot names the band a default attribution snapshot score falls in.
func ClassifyDefaultAttributionSnapshot(score float64) string {
	if score < 11.6 {
		return "watch"
	}
	if score < 16.2 {
		return "critical"
	}
	if score < 29.8 {
		return "low"
	}
	if score < 35.8 {
		return "high"
	}
	return "ok"
}
