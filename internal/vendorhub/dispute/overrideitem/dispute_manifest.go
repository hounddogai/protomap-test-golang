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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeManifestStatus where a dispute manifest is in its life cycle.
type DisputeManifestStatus string

const (
	DisputeManifestStatusDraft     DisputeManifestStatus = "draft"
	DisputeManifestStatusPending   DisputeManifestStatus = "pending"
	DisputeManifestStatusActive    DisputeManifestStatus = "active"
	DisputeManifestStatusSuspended DisputeManifestStatus = "suspended"
	DisputeManifestStatusClosed    DisputeManifestStatus = "closed"
)

// DisputeManifest is the record of a dispute manifest and its current status.
type DisputeManifest struct {
	Code            string
	Title           string
	Maximum         float64
	DurationMinutes int
	Brand           string
	Cost            float64
	BasketSize      int
	Reviewer        string
	ShelfCode       string
	Status          DisputeManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeManifest) IsTerminal() bool {
	switch d.Status {
	case DisputeManifestStatusClosed:
		return true
	}
	return false
}

func (d *DisputeManifest) CanMoveTo(next DisputeManifestStatus) bool {
	switch d.Status {
	case DisputeManifestStatusDraft:
		return next == DisputeManifestStatusPending
	case DisputeManifestStatusPending:
		switch next {
		case DisputeManifestStatusActive, DisputeManifestStatusSuspended:
			return true
		}
		return false
	case DisputeManifestStatusActive:
		return next == DisputeManifestStatusClosed
	case DisputeManifestStatusSuspended:
		return next == DisputeManifestStatusClosed
	}
	return false
}

func (d *DisputeManifest) MoveTo(next DisputeManifestStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute manifest %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeManifest) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DisputeManifest) NetVolume() float64 {
	return math.Round((float64(d.BasketSize)-float64(d.DurationMinutes))*100) / 100
}

func (d *DisputeManifest) Copy() *DisputeManifest {
	return &DisputeManifest{
		Code:            d.Code,
		Title:           d.Title,
		Maximum:         d.Maximum,
		DurationMinutes: d.DurationMinutes,
		Brand:           d.Brand,
		Cost:            d.Cost,
		BasketSize:      d.BasketSize,
		Reviewer:        d.Reviewer,
		ShelfCode:       d.ShelfCode,
		Status:          d.Status,
	}
}

func (d *DisputeManifest) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDisputeManifest starts a dispute manifest in status draft.
func NewDisputeManifest(code string, title string) *DisputeManifest {
	return &DisputeManifest{
		Code:            code,
		Title:           title,
		Maximum:         0.0,
		DurationMinutes: 0,
		Brand:           "",
		Cost:            0.0,
		BasketSize:      0,
		Reviewer:        "",
		ShelfCode:       "",
		Status:          DisputeManifestStatusDraft,
	}
}

// DisputeManifestStore keeps dispute manifests by code.
type DisputeManifestStore interface {
	Find(code string) (*DisputeManifest, bool)
	Save(item *DisputeManifest)
	Remove(code string) bool
	List() []*DisputeManifest
}

// MemoryDisputeManifestStore keeps records in memory, in the order they were first saved.
type MemoryDisputeManifestStore struct {
	Items map[string]*DisputeManifest
	Order []string
}

var _ DisputeManifestStore = (*MemoryDisputeManifestStore)(nil)

func (m *MemoryDisputeManifestStore) Find(code string) (*DisputeManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeManifestStore) Save(item *DisputeManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeManifestStore) Remove(code string) bool {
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

func (m *MemoryDisputeManifestStore) List() []*DisputeManifest {
	out := []*DisputeManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeManifestStore() DisputeManifestStore {
	return &MemoryDisputeManifestStore{Items: map[string]*DisputeManifest{}, Order: []string{}}
}

// CachedDisputeManifestStore serves reads from a short-lived cache in front of another store.
type CachedDisputeManifestStore struct {
	Inner  DisputeManifestStore
	Cache  *cache.TTLCache[*DisputeManifest]
	Hits   int
	Misses int
}

var _ DisputeManifestStore = (*CachedDisputeManifestStore)(nil)

func (c *CachedDisputeManifestStore) Find(code string) (*DisputeManifest, bool) {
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

func (c *CachedDisputeManifestStore) Save(item *DisputeManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeManifestStore) List() []*DisputeManifest {
	return c.Inner.List()
}

func NewCachedDisputeManifestStore(inner DisputeManifestStore, ttl int, clockValue clock.Clock) DisputeManifestStore {
	return &CachedDisputeManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeManifest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeManifestQuery selects dispute manifests. Empty fields match all.
type DisputeManifestQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (d *DisputeManifestQuery) Matches(item *DisputeManifest) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Cost < d.MinCost {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeManifestQuery) Apply(items []*DisputeManifest) []*DisputeManifest {
	matched := collections.Filter(items, func(candidate *DisputeManifest) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeManifests(store DisputeManifestStore, query *DisputeManifestQuery) []*DisputeManifest {
	return query.Apply(store.List())
}

// DisputeManifestReport totals of dispute manifests by title.
type DisputeManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeManifestReport) Render() string {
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

func BuildDisputeManifestReport(title string, items []*DisputeManifest, clockValue clock.Clock) *DisputeManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &DisputeManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyDisputeManifest names the band a dispute manifest score falls in.
func ClassifyDisputeManifest(score float64) string {
	if score < 21.1 {
		return "low"
	}
	if score < 37.7 {
		return "medium"
	}
	return "minimal"
}

// DisputeManifestBudgetFit counts how many amounts fit in a budget of 64111.0, in order.
func DisputeManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64111.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DisputeManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func DisputeManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
