package estimate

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

// MarkdownBaselineStatus where a markdown baseline is in its life cycle.
type MarkdownBaselineStatus string

const (
	MarkdownBaselineStatusNew     MarkdownBaselineStatus = "new"
	MarkdownBaselineStatusQueued  MarkdownBaselineStatus = "queued"
	MarkdownBaselineStatusRunning MarkdownBaselineStatus = "running"
	MarkdownBaselineStatusDone    MarkdownBaselineStatus = "done"
	MarkdownBaselineStatusFailed  MarkdownBaselineStatus = "failed"
)

// MarkdownBaseline is one markdown baseline, with what the planners need to act on it.
type MarkdownBaseline struct {
	Code      string
	Name      string
	GraceDays int
	Score     float64
	Discount  float64
	StoreID   string
	Status    MarkdownBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownBaseline) IsTerminal() bool {
	switch m.Status {
	case MarkdownBaselineStatusFailed:
		return true
	}
	return false
}

func (m *MarkdownBaseline) CanMoveTo(next MarkdownBaselineStatus) bool {
	switch m.Status {
	case MarkdownBaselineStatusNew:
		return next == MarkdownBaselineStatusQueued
	case MarkdownBaselineStatusQueued:
		switch next {
		case MarkdownBaselineStatusRunning, MarkdownBaselineStatusDone:
			return true
		}
		return false
	case MarkdownBaselineStatusRunning:
		switch next {
		case MarkdownBaselineStatusDone, MarkdownBaselineStatusFailed:
			return true
		}
		return false
	case MarkdownBaselineStatusDone:
		return next == MarkdownBaselineStatusFailed
	}
	return false
}

func (m *MarkdownBaseline) MoveTo(next MarkdownBaselineStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown baseline %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownBaseline) Label() string {
	return fmt.Sprintf("%v %v", "markdown baseline", m.Code)
}

func (m *MarkdownBaseline) ProjectedLoad() float64 {
	return math.Round((float64(m.GraceDays)+m.Score)*100) / 100
}

func (m *MarkdownBaseline) Copy() *MarkdownBaseline {
	return &MarkdownBaseline{
		Code:      m.Code,
		Name:      m.Name,
		GraceDays: m.GraceDays,
		Score:     m.Score,
		Discount:  m.Discount,
		StoreID:   m.StoreID,
		Status:    m.Status,
	}
}

func (m *MarkdownBaseline) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewMarkdownBaseline starts a markdown baseline in status new.
func NewMarkdownBaseline(code string, name string) *MarkdownBaseline {
	return &MarkdownBaseline{
		Code:      code,
		Name:      name,
		GraceDays: 0,
		Score:     0.0,
		Discount:  0.0,
		StoreID:   "",
		Status:    MarkdownBaselineStatusNew,
	}
}

// MarkdownBaselineStore keeps markdown baselines by code.
type MarkdownBaselineStore interface {
	Find(code string) (*MarkdownBaseline, bool)
	Save(item *MarkdownBaseline)
	Remove(code string) bool
	List() []*MarkdownBaseline
}

// MemoryMarkdownBaselineStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownBaselineStore struct {
	Items map[string]*MarkdownBaseline
	Order []string
}

var _ MarkdownBaselineStore = (*MemoryMarkdownBaselineStore)(nil)

func (m *MemoryMarkdownBaselineStore) Find(code string) (*MarkdownBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownBaselineStore) Save(item *MarkdownBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownBaselineStore) Remove(code string) bool {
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

func (m *MemoryMarkdownBaselineStore) List() []*MarkdownBaseline {
	out := []*MarkdownBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownBaselineStore() MarkdownBaselineStore {
	return &MemoryMarkdownBaselineStore{Items: map[string]*MarkdownBaseline{}, Order: []string{}}
}

// CachedMarkdownBaselineStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownBaselineStore struct {
	Inner  MarkdownBaselineStore
	Cache  *cache.TTLCache[*MarkdownBaseline]
	Hits   int
	Misses int
}

var _ MarkdownBaselineStore = (*CachedMarkdownBaselineStore)(nil)

func (c *CachedMarkdownBaselineStore) Find(code string) (*MarkdownBaseline, bool) {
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

func (c *CachedMarkdownBaselineStore) Save(item *MarkdownBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownBaselineStore) List() []*MarkdownBaseline {
	return c.Inner.List()
}

func NewCachedMarkdownBaselineStore(inner MarkdownBaselineStore, ttl int, clockValue clock.Clock) MarkdownBaselineStore {
	return &CachedMarkdownBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownBaselineQuery selects markdown baselines. Empty fields match all.
type MarkdownBaselineQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (m *MarkdownBaselineQuery) Matches(item *MarkdownBaseline) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.Score < m.MinScore {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownBaselineQuery) Apply(items []*MarkdownBaseline) []*MarkdownBaseline {
	matched := collections.Filter(items, func(candidate *MarkdownBaseline) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownBaselines(store MarkdownBaselineStore, query *MarkdownBaselineQuery) []*MarkdownBaseline {
	return query.Apply(store.List())
}

// MarkdownBaselineReport totals of markdown baselines by name.
type MarkdownBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownBaselineReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownBaselineReport(title string, items []*MarkdownBaseline, clockValue clock.Clock) *MarkdownBaselineReport {
	groups := collections.GroupBy(items, func(entry *MarkdownBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *MarkdownBaseline) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &MarkdownBaselineReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyMarkdownBaseline names the band a markdown baseline score falls in.
func ClassifyMarkdownBaseline(score float64) string {
	if score < 36.6 {
		return "minimal"
	}
	if score < 94.5 {
		return "medium"
	}
	return "low"
}

// ProbeMarkdownBaseline runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownBaseline() int {
	policy := retry.DefaultPolicy("markdown-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeMarkdownBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
