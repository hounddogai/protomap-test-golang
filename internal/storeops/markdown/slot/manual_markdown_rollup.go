package slot

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualMarkdownRollupStatus where a manual markdown rollup is in its life cycle.
type ManualMarkdownRollupStatus string

const (
	ManualMarkdownRollupStatusIdle     ManualMarkdownRollupStatus = "idle"
	ManualMarkdownRollupStatusWarming  ManualMarkdownRollupStatus = "warming"
	ManualMarkdownRollupStatusReady    ManualMarkdownRollupStatus = "ready"
	ManualMarkdownRollupStatusDraining ManualMarkdownRollupStatus = "draining"
	ManualMarkdownRollupStatusStopped  ManualMarkdownRollupStatus = "stopped"
)

// ManualMarkdownRollup is a manual markdown rollup. Its code is unique within a tenant.
type ManualMarkdownRollup struct {
	Code       string
	Title      string
	ListPrice  float64
	Notes      string
	Threshold  float64
	Timezone   string
	MarginRate float64
	EndsAt     int
	GraceDays  int
	Reviewer   string
	Ratio      float64
	Status     ManualMarkdownRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualMarkdownRollup) IsTerminal() bool {
	switch m.Status {
	case ManualMarkdownRollupStatusStopped:
		return true
	}
	return false
}

func (m *ManualMarkdownRollup) CanMoveTo(next ManualMarkdownRollupStatus) bool {
	switch m.Status {
	case ManualMarkdownRollupStatusIdle:
		return next == ManualMarkdownRollupStatusReady || next == ManualMarkdownRollupStatusDraining
	case ManualMarkdownRollupStatusWarming:
		switch next {
		case ManualMarkdownRollupStatusReady, ManualMarkdownRollupStatusStopped:
			return true
		}
		return false
	case ManualMarkdownRollupStatusReady:
		return next == ManualMarkdownRollupStatusStopped
	case ManualMarkdownRollupStatusDraining:
		return next == ManualMarkdownRollupStatusStopped
	}
	return false
}

func (m *ManualMarkdownRollup) MoveTo(next ManualMarkdownRollupStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual markdown rollup %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.EndsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualMarkdownRollup) Label() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Title)
}

func (m *ManualMarkdownRollup) NetLoad() float64 {
	return math.Round((float64(m.EndsAt)-m.MarginRate)*100) / 100
}

func (m *ManualMarkdownRollup) Copy() *ManualMarkdownRollup {
	return &ManualMarkdownRollup{
		Code:       m.Code,
		Title:      m.Title,
		ListPrice:  m.ListPrice,
		Notes:      m.Notes,
		Threshold:  m.Threshold,
		Timezone:   m.Timezone,
		MarginRate: m.MarginRate,
		EndsAt:     m.EndsAt,
		GraceDays:  m.GraceDays,
		Reviewer:   m.Reviewer,
		Ratio:      m.Ratio,
		Status:     m.Status,
	}
}

func (m *ManualMarkdownRollup) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewManualMarkdownRollup starts a manual markdown rollup in status idle.
func NewManualMarkdownRollup(code string, title string) *ManualMarkdownRollup {
	return &ManualMarkdownRollup{
		Code:       code,
		Title:      title,
		ListPrice:  0.0,
		Notes:      "",
		Threshold:  0.0,
		Timezone:   "",
		MarginRate: 0.0,
		EndsAt:     0,
		GraceDays:  0,
		Reviewer:   "",
		Ratio:      0.0,
		Status:     ManualMarkdownRollupStatusIdle,
	}
}

// ManualMarkdownRollupStore keeps manual markdown rollups by code.
type ManualMarkdownRollupStore interface {
	Find(code string) (*ManualMarkdownRollup, bool)
	Save(item *ManualMarkdownRollup)
	Remove(code string) bool
	List() []*ManualMarkdownRollup
}

// MemoryManualMarkdownRollupStore keeps records in memory, in the order they were first saved.
type MemoryManualMarkdownRollupStore struct {
	Items map[string]*ManualMarkdownRollup
	Order []string
}

var _ ManualMarkdownRollupStore = (*MemoryManualMarkdownRollupStore)(nil)

func (m *MemoryManualMarkdownRollupStore) Find(code string) (*ManualMarkdownRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualMarkdownRollupStore) Save(item *ManualMarkdownRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualMarkdownRollupStore) Remove(code string) bool {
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

func (m *MemoryManualMarkdownRollupStore) List() []*ManualMarkdownRollup {
	out := []*ManualMarkdownRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualMarkdownRollupStore() ManualMarkdownRollupStore {
	return &MemoryManualMarkdownRollupStore{Items: map[string]*ManualMarkdownRollup{}, Order: []string{}}
}

// CachedManualMarkdownRollupStore serves reads from a short-lived cache in front of another store.
type CachedManualMarkdownRollupStore struct {
	Inner  ManualMarkdownRollupStore
	Cache  *cache.TTLCache[*ManualMarkdownRollup]
	Hits   int
	Misses int
}

var _ ManualMarkdownRollupStore = (*CachedManualMarkdownRollupStore)(nil)

func (c *CachedManualMarkdownRollupStore) Find(code string) (*ManualMarkdownRollup, bool) {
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

func (c *CachedManualMarkdownRollupStore) Save(item *ManualMarkdownRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualMarkdownRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualMarkdownRollupStore) List() []*ManualMarkdownRollup {
	return c.Inner.List()
}

func NewCachedManualMarkdownRollupStore(inner ManualMarkdownRollupStore, ttl int, clockValue clock.Clock) ManualMarkdownRollupStore {
	return &CachedManualMarkdownRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualMarkdownRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualMarkdownRollupQuery selects manual markdown rollups. Empty fields match all.
type ManualMarkdownRollupQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (m *ManualMarkdownRollupQuery) Matches(item *ManualMarkdownRollup) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.Threshold < m.MinThreshold {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualMarkdownRollupQuery) Apply(items []*ManualMarkdownRollup) []*ManualMarkdownRollup {
	matched := collections.Filter(items, func(candidate *ManualMarkdownRollup) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualMarkdownRollups(store ManualMarkdownRollupStore, query *ManualMarkdownRollupQuery) []*ManualMarkdownRollup {
	return query.Apply(store.List())
}

func ManualMarkdownRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeManualMarkdownRollup runs the default retry policy against a probe that succeeds late.
func ProbeManualMarkdownRollup() int {
	policy := retry.DefaultPolicy("manual-markdown-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
