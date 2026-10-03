// Package snapshot holds the regional elasticity snapshot records of pricingops's elasticity work, and the
// rules, stores, and calculations around them.
package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalElasticitySnapshotStatus where a regional elasticity snapshot is in its life cycle.
type RegionalElasticitySnapshotStatus string

const (
	RegionalElasticitySnapshotStatusNew     RegionalElasticitySnapshotStatus = "new"
	RegionalElasticitySnapshotStatusQueued  RegionalElasticitySnapshotStatus = "queued"
	RegionalElasticitySnapshotStatusRunning RegionalElasticitySnapshotStatus = "running"
	RegionalElasticitySnapshotStatusDone    RegionalElasticitySnapshotStatus = "done"
	RegionalElasticitySnapshotStatusFailed  RegionalElasticitySnapshotStatus = "failed"
)

// RegionalElasticitySnapshot is a regional elasticity snapshot as the elasticity team keeps it.
type RegionalElasticitySnapshot struct {
	Code      string
	Name      string
	EndsAt    int
	VendorID  string
	UnitPrice float64
	Channel   string
	Status    RegionalElasticitySnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalElasticitySnapshot) IsTerminal() bool {
	switch r.Status {
	case RegionalElasticitySnapshotStatusFailed:
		return true
	}
	return false
}

func (r *RegionalElasticitySnapshot) CanMoveTo(next RegionalElasticitySnapshotStatus) bool {
	switch r.Status {
	case RegionalElasticitySnapshotStatusNew:
		switch next {
		case RegionalElasticitySnapshotStatusRunning:
			return true
		}
		return false
	case RegionalElasticitySnapshotStatusQueued:
		switch next {
		case RegionalElasticitySnapshotStatusRunning, RegionalElasticitySnapshotStatusFailed:
			return true
		}
		return false
	case RegionalElasticitySnapshotStatusRunning:
		switch next {
		case RegionalElasticitySnapshotStatusDone, RegionalElasticitySnapshotStatusFailed:
			return true
		}
		return false
	case RegionalElasticitySnapshotStatusDone:
		return next == RegionalElasticitySnapshotStatusFailed
	}
	return false
}

func (r *RegionalElasticitySnapshot) MoveTo(next RegionalElasticitySnapshotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional elasticity snapshot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalElasticitySnapshot) Label() string {
	return fmt.Sprintf("%v %v", "regional elasticity snapshot", r.Code)
}

func (r *RegionalElasticitySnapshot) EffectiveTotal() float64 {
	return math.Round((r.UnitPrice-float64(r.EndsAt))*100) / 100
}

func (r *RegionalElasticitySnapshot) Copy() *RegionalElasticitySnapshot {
	return &RegionalElasticitySnapshot{
		Code:      r.Code,
		Name:      r.Name,
		EndsAt:    r.EndsAt,
		VendorID:  r.VendorID,
		UnitPrice: r.UnitPrice,
		Channel:   r.Channel,
		Status:    r.Status,
	}
}

func (r *RegionalElasticitySnapshot) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRegionalElasticitySnapshot starts a regional elasticity snapshot in status new.
func NewRegionalElasticitySnapshot(code string, name string) *RegionalElasticitySnapshot {
	return &RegionalElasticitySnapshot{
		Code:      code,
		Name:      name,
		EndsAt:    0,
		VendorID:  "",
		UnitPrice: 0.0,
		Channel:   "",
		Status:    RegionalElasticitySnapshotStatusNew,
	}
}

// RegionalElasticitySnapshotStore keeps regional elasticity snapshots by code.
type RegionalElasticitySnapshotStore interface {
	Find(code string) (*RegionalElasticitySnapshot, bool)
	Save(item *RegionalElasticitySnapshot)
	Remove(code string) bool
	List() []*RegionalElasticitySnapshot
}

// MemoryRegionalElasticitySnapshotStore keeps records in memory, in the order they were first saved.
type MemoryRegionalElasticitySnapshotStore struct {
	Items map[string]*RegionalElasticitySnapshot
	Order []string
}

var _ RegionalElasticitySnapshotStore = (*MemoryRegionalElasticitySnapshotStore)(nil)

func (m *MemoryRegionalElasticitySnapshotStore) Find(code string) (*RegionalElasticitySnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalElasticitySnapshotStore) Save(item *RegionalElasticitySnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalElasticitySnapshotStore) Remove(code string) bool {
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

func (m *MemoryRegionalElasticitySnapshotStore) List() []*RegionalElasticitySnapshot {
	out := []*RegionalElasticitySnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalElasticitySnapshotStore() RegionalElasticitySnapshotStore {
	return &MemoryRegionalElasticitySnapshotStore{
		Items: map[string]*RegionalElasticitySnapshot{},
		Order: []string{},
	}
}

// CachedRegionalElasticitySnapshotStore serves reads from a short-lived cache in front of another store.
type CachedRegionalElasticitySnapshotStore struct {
	Inner  RegionalElasticitySnapshotStore
	Cache  *cache.TTLCache[*RegionalElasticitySnapshot]
	Hits   int
	Misses int
}

var _ RegionalElasticitySnapshotStore = (*CachedRegionalElasticitySnapshotStore)(nil)

func (c *CachedRegionalElasticitySnapshotStore) Find(code string) (*RegionalElasticitySnapshot, bool) {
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

func (c *CachedRegionalElasticitySnapshotStore) Save(item *RegionalElasticitySnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalElasticitySnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalElasticitySnapshotStore) List() []*RegionalElasticitySnapshot {
	return c.Inner.List()
}

func NewCachedRegionalElasticitySnapshotStore(inner RegionalElasticitySnapshotStore, ttl int, clockValue clock.Clock) RegionalElasticitySnapshotStore {
	return &CachedRegionalElasticitySnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalElasticitySnapshot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalElasticitySnapshotQuery selects regional elasticity snapshots. Empty fields match all.
type RegionalElasticitySnapshotQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (r *RegionalElasticitySnapshotQuery) Matches(item *RegionalElasticitySnapshot) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.UnitPrice < r.MinUnitPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalElasticitySnapshotQuery) Apply(items []*RegionalElasticitySnapshot) []*RegionalElasticitySnapshot {
	matched := collections.Filter(items, func(candidate *RegionalElasticitySnapshot) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalElasticitySnapshots(store RegionalElasticitySnapshotStore, query *RegionalElasticitySnapshotQuery) []*RegionalElasticitySnapshot {
	return query.Apply(store.List())
}

// RegionalElasticitySnapshotView how screens and exports show a regional elasticity snapshot.
type RegionalElasticitySnapshotView struct {
	CodeText    string
	Name        string
	EndsAt      string
	VendorID    string
	UnitPrice   string
	Channel     string
	StatusLabel string
}

func ToRegionalElasticitySnapshotView(item *RegionalElasticitySnapshot) *RegionalElasticitySnapshotView {
	return &RegionalElasticitySnapshotView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 120),
		EndsAt:      strconv.Itoa(item.EndsAt),
		VendorID:    item.VendorID,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Channel:     item.Channel,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalElasticitySnapshotViews(items []*RegionalElasticitySnapshot) []*RegionalElasticitySnapshotView {
	views := []*RegionalElasticitySnapshotView{}
	for _, item := range items {
		views = append(views, ToRegionalElasticitySnapshotView(item))
	}
	return views
}

func SumRegionalElasticitySnapshotView(view *RegionalElasticitySnapshotView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedEndsAt) + parsedUnitPrice, nil
}

// RegionalElasticitySnapshotReport totals of regional elasticity snapshots by channel.
type RegionalElasticitySnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalElasticitySnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalElasticitySnapshotReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalElasticitySnapshotReport(title string, items []*RegionalElasticitySnapshot, clockValue clock.Clock) *RegionalElasticitySnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &RegionalElasticitySnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyRegionalElasticitySnapshot names the band a regional elasticity snapshot score falls in.
func ClassifyRegionalElasticitySnapshot(score float64) string {
	if score < 30.2 {
		return "minimal"
	}
	if score < 43.1 {
		return "low"
	}
	if score < 47.8 {
		return "critical"
	}
	if score < 68.4 {
		return "medium"
	}
	return "watch"
}

func RegionalElasticitySnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
