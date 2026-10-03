package checkpoint

import (
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementPolicyStore keeps settlement policies by code.
type SettlementPolicyStore interface {
	Find(code string) (*SettlementPolicy, bool)
	Save(item *SettlementPolicy)
	Remove(code string) bool
	List() []*SettlementPolicy
}

// MemorySettlementPolicyStore keeps records in memory, in the order they were first saved.
type MemorySettlementPolicyStore struct {
	Items map[string]*SettlementPolicy
	Order []string
}

var _ SettlementPolicyStore = (*MemorySettlementPolicyStore)(nil)

func (m *MemorySettlementPolicyStore) Find(code string) (*SettlementPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementPolicyStore) Save(item *SettlementPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementPolicyStore) Remove(code string) bool {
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

func (m *MemorySettlementPolicyStore) List() []*SettlementPolicy {
	out := []*SettlementPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementPolicyStore() SettlementPolicyStore {
	return &MemorySettlementPolicyStore{Items: map[string]*SettlementPolicy{}, Order: []string{}}
}

// CachedSettlementPolicyStore serves reads from a short-lived cache in front of another store.
type CachedSettlementPolicyStore struct {
	Inner  SettlementPolicyStore
	Cache  *cache.TTLCache[*SettlementPolicy]
	Hits   int
	Misses int
}

var _ SettlementPolicyStore = (*CachedSettlementPolicyStore)(nil)

func (c *CachedSettlementPolicyStore) Find(code string) (*SettlementPolicy, bool) {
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

func (c *CachedSettlementPolicyStore) Save(item *SettlementPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementPolicyStore) List() []*SettlementPolicy {
	return c.Inner.List()
}

func NewCachedSettlementPolicyStore(inner SettlementPolicyStore, ttl int, clockValue clock.Clock) SettlementPolicyStore {
	return &CachedSettlementPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementPolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementPolicyQuery selects settlement policies. Empty fields match all.
type SettlementPolicyQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *SettlementPolicyQuery) Matches(item *SettlementPolicy) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementPolicyQuery) Apply(items []*SettlementPolicy) []*SettlementPolicy {
	matched := collections.Filter(items, func(candidate *SettlementPolicy) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementPolicies(store SettlementPolicyStore, query *SettlementPolicyQuery) []*SettlementPolicy {
	return query.Apply(store.List())
}

func SettlementPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// SettlementPolicyBudgetFit counts how many amounts fit in a budget of 80380.0, in order.
func SettlementPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80380.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
