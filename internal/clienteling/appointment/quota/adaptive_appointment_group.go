package quota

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

// AdaptiveAppointmentGroupStatus where a adaptive appointment group is in its life cycle.
type AdaptiveAppointmentGroupStatus string

const (
	AdaptiveAppointmentGroupStatusIdle     AdaptiveAppointmentGroupStatus = "idle"
	AdaptiveAppointmentGroupStatusWarming  AdaptiveAppointmentGroupStatus = "warming"
	AdaptiveAppointmentGroupStatusReady    AdaptiveAppointmentGroupStatus = "ready"
	AdaptiveAppointmentGroupStatusDraining AdaptiveAppointmentGroupStatus = "draining"
	AdaptiveAppointmentGroupStatusStopped  AdaptiveAppointmentGroupStatus = "stopped"
)

// AdaptiveAppointmentGroup is a adaptive appointment group. Its code is unique within a tenant.
type AdaptiveAppointmentGroup struct {
	Code      string
	Title     string
	GraceDays int
	Rate      float64
	Limit     int
	Status    AdaptiveAppointmentGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAppointmentGroup) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAppointmentGroupStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveAppointmentGroup) CanMoveTo(next AdaptiveAppointmentGroupStatus) bool {
	switch a.Status {
	case AdaptiveAppointmentGroupStatusIdle:
		return next == AdaptiveAppointmentGroupStatusReady
	case AdaptiveAppointmentGroupStatusWarming:
		switch next {
		case AdaptiveAppointmentGroupStatusReady:
			return true
		}
		return false
	case AdaptiveAppointmentGroupStatusReady:
		switch next {
		case AdaptiveAppointmentGroupStatusDraining, AdaptiveAppointmentGroupStatusStopped:
			return true
		}
		return false
	case AdaptiveAppointmentGroupStatusDraining:
		return next == AdaptiveAppointmentGroupStatusStopped
	}
	return false
}

func (a *AdaptiveAppointmentGroup) MoveTo(next AdaptiveAppointmentGroupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive appointment group %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveAppointmentGroup) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AdaptiveAppointmentGroup) WeightedTotal() float64 {
	return math.Round(a.Rate*float64(a.Limit)*100) / 100
}

func (a *AdaptiveAppointmentGroup) Copy() *AdaptiveAppointmentGroup {
	return &AdaptiveAppointmentGroup{
		Code:      a.Code,
		Title:     a.Title,
		GraceDays: a.GraceDays,
		Rate:      a.Rate,
		Limit:     a.Limit,
		Status:    a.Status,
	}
}

func (a *AdaptiveAppointmentGroup) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveAppointmentGroup starts a adaptive appointment group in status idle.
func NewAdaptiveAppointmentGroup(code string, title string) *AdaptiveAppointmentGroup {
	return &AdaptiveAppointmentGroup{
		Code:      code,
		Title:     title,
		GraceDays: 0,
		Rate:      0.0,
		Limit:     0,
		Status:    AdaptiveAppointmentGroupStatusIdle,
	}
}

// AdaptiveAppointmentGroupStore keeps adaptive appointment groups by code.
type AdaptiveAppointmentGroupStore interface {
	Find(code string) (*AdaptiveAppointmentGroup, bool)
	Save(item *AdaptiveAppointmentGroup)
	Remove(code string) bool
	List() []*AdaptiveAppointmentGroup
}

// MemoryAdaptiveAppointmentGroupStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveAppointmentGroupStore struct {
	Items map[string]*AdaptiveAppointmentGroup
	Order []string
}

var _ AdaptiveAppointmentGroupStore = (*MemoryAdaptiveAppointmentGroupStore)(nil)

func (m *MemoryAdaptiveAppointmentGroupStore) Find(code string) (*AdaptiveAppointmentGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveAppointmentGroupStore) Save(item *AdaptiveAppointmentGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveAppointmentGroupStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveAppointmentGroupStore) List() []*AdaptiveAppointmentGroup {
	out := []*AdaptiveAppointmentGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveAppointmentGroupStore() AdaptiveAppointmentGroupStore {
	return &MemoryAdaptiveAppointmentGroupStore{
		Items: map[string]*AdaptiveAppointmentGroup{},
		Order: []string{},
	}
}

// CachedAdaptiveAppointmentGroupStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveAppointmentGroupStore struct {
	Inner  AdaptiveAppointmentGroupStore
	Cache  *cache.TTLCache[*AdaptiveAppointmentGroup]
	Hits   int
	Misses int
}

var _ AdaptiveAppointmentGroupStore = (*CachedAdaptiveAppointmentGroupStore)(nil)

func (c *CachedAdaptiveAppointmentGroupStore) Find(code string) (*AdaptiveAppointmentGroup, bool) {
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

func (c *CachedAdaptiveAppointmentGroupStore) Save(item *AdaptiveAppointmentGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveAppointmentGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveAppointmentGroupStore) List() []*AdaptiveAppointmentGroup {
	return c.Inner.List()
}

func NewCachedAdaptiveAppointmentGroupStore(inner AdaptiveAppointmentGroupStore, ttl int, clockValue clock.Clock) AdaptiveAppointmentGroupStore {
	return &CachedAdaptiveAppointmentGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveAppointmentGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveAppointmentGroupQuery selects adaptive appointment groups. Empty fields match all.
type AdaptiveAppointmentGroupQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (a *AdaptiveAppointmentGroupQuery) Matches(item *AdaptiveAppointmentGroup) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.GraceDays < a.MinGraceDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveAppointmentGroupQuery) Apply(items []*AdaptiveAppointmentGroup) []*AdaptiveAppointmentGroup {
	matched := collections.Filter(items, func(candidate *AdaptiveAppointmentGroup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveAppointmentGroups(store AdaptiveAppointmentGroupStore, query *AdaptiveAppointmentGroupQuery) []*AdaptiveAppointmentGroup {
	return query.Apply(store.List())
}

// AdaptiveAppointmentGroupReport totals of adaptive appointment groups by title.
type AdaptiveAppointmentGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveAppointmentGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveAppointmentGroupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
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

func BuildAdaptiveAppointmentGroupReport(title string, items []*AdaptiveAppointmentGroup, clockValue clock.Clock) *AdaptiveAppointmentGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &AdaptiveAppointmentGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyAdaptiveAppointmentGroup names the band a adaptive appointment group score falls in.
func ClassifyAdaptiveAppointmentGroup(score float64) string {
	if score < 44.6 {
		return "elevated"
	}
	if score < 51.6 {
		return "high"
	}
	if score < 75.3 {
		return "ok"
	}
	if score < 80.6 {
		return "low"
	}
	return "medium"
}

func MergeAdaptiveAppointmentGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAdaptiveAppointmentGroup runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveAppointmentGroup() int {
	policy := retry.DefaultPolicy("adaptive-appointment-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AdaptiveAppointmentGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
