package fallbackbasketadjustment

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyBasketPlanStatus where a legacy basket plan is in its life cycle.
type LegacyBasketPlanStatus string

const (
	LegacyBasketPlanStatusProposed  LegacyBasketPlanStatus = "proposed"
	LegacyBasketPlanStatusApproved  LegacyBasketPlanStatus = "approved"
	LegacyBasketPlanStatusRejected  LegacyBasketPlanStatus = "rejected"
	LegacyBasketPlanStatusWithdrawn LegacyBasketPlanStatus = "withdrawn"
)

// LegacyBasketPlan is a legacy basket plan. Its code is unique within a tenant.
type LegacyBasketPlan struct {
	Code            string
	Name            string
	Maximum         float64
	WindowDays      int
	UpdatedAt       int
	Reviewer        string
	Channel         string
	DurationMinutes int
	Unit            string
	Status          LegacyBasketPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyBasketPlan) IsTerminal() bool {
	switch l.Status {
	case LegacyBasketPlanStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyBasketPlan) CanMoveTo(next LegacyBasketPlanStatus) bool {
	switch l.Status {
	case LegacyBasketPlanStatusProposed:
		switch next {
		case LegacyBasketPlanStatusApproved:
			return true
		}
		return false
	case LegacyBasketPlanStatusApproved:
		switch next {
		case LegacyBasketPlanStatusWithdrawn:
			return true
		}
		return false
	case LegacyBasketPlanStatusRejected:
		return next == LegacyBasketPlanStatusWithdrawn
	}
	return false
}

func (l *LegacyBasketPlan) MoveTo(next LegacyBasketPlanStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy basket plan %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyBasketPlan) Label() string {
	return fmt.Sprintf("%v %v", "legacy basket plan", l.Code)
}

func (l *LegacyBasketPlan) NetLoad() float64 {
	return math.Round((float64(l.UpdatedAt)+float64(l.WindowDays))*100) / 100
}

func (l *LegacyBasketPlan) Copy() *LegacyBasketPlan {
	return &LegacyBasketPlan{
		Code:            l.Code,
		Name:            l.Name,
		Maximum:         l.Maximum,
		WindowDays:      l.WindowDays,
		UpdatedAt:       l.UpdatedAt,
		Reviewer:        l.Reviewer,
		Channel:         l.Channel,
		DurationMinutes: l.DurationMinutes,
		Unit:            l.Unit,
		Status:          l.Status,
	}
}

func (l *LegacyBasketPlan) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyBasketPlan starts a legacy basket plan in status proposed.
func NewLegacyBasketPlan(code string, name string) *LegacyBasketPlan {
	return &LegacyBasketPlan{
		Code:            code,
		Name:            name,
		Maximum:         0.0,
		WindowDays:      0,
		UpdatedAt:       0,
		Reviewer:        "",
		Channel:         "",
		DurationMinutes: 0,
		Unit:            "",
		Status:          LegacyBasketPlanStatusProposed,
	}
}

// LegacyBasketPlanStore keeps legacy basket plans by code.
type LegacyBasketPlanStore interface {
	Find(code string) (*LegacyBasketPlan, bool)
	Save(item *LegacyBasketPlan)
	Remove(code string) bool
	List() []*LegacyBasketPlan
}

// MemoryLegacyBasketPlanStore keeps records in memory, in the order they were first saved.
type MemoryLegacyBasketPlanStore struct {
	Items map[string]*LegacyBasketPlan
	Order []string
}

var _ LegacyBasketPlanStore = (*MemoryLegacyBasketPlanStore)(nil)

func (m *MemoryLegacyBasketPlanStore) Find(code string) (*LegacyBasketPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyBasketPlanStore) Save(item *LegacyBasketPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyBasketPlanStore) Remove(code string) bool {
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

func (m *MemoryLegacyBasketPlanStore) List() []*LegacyBasketPlan {
	out := []*LegacyBasketPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyBasketPlanStore() LegacyBasketPlanStore {
	return &MemoryLegacyBasketPlanStore{Items: map[string]*LegacyBasketPlan{}, Order: []string{}}
}

// CachedLegacyBasketPlanStore serves reads from a short-lived cache in front of another store.
type CachedLegacyBasketPlanStore struct {
	Inner  LegacyBasketPlanStore
	Cache  *cache.TTLCache[*LegacyBasketPlan]
	Hits   int
	Misses int
}

var _ LegacyBasketPlanStore = (*CachedLegacyBasketPlanStore)(nil)

func (c *CachedLegacyBasketPlanStore) Find(code string) (*LegacyBasketPlan, bool) {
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

func (c *CachedLegacyBasketPlanStore) Save(item *LegacyBasketPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyBasketPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyBasketPlanStore) List() []*LegacyBasketPlan {
	return c.Inner.List()
}

func NewCachedLegacyBasketPlanStore(inner LegacyBasketPlanStore, ttl int, clockValue clock.Clock) LegacyBasketPlanStore {
	return &CachedLegacyBasketPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyBasketPlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyBasketPlanQuery selects legacy basket plans. Empty fields match all.
type LegacyBasketPlanQuery struct {
	Channel    string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (l *LegacyBasketPlanQuery) Matches(item *LegacyBasketPlan) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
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

func (l *LegacyBasketPlanQuery) Apply(items []*LegacyBasketPlan) []*LegacyBasketPlan {
	matched := collections.Filter(items, func(candidate *LegacyBasketPlan) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyBasketPlans(store LegacyBasketPlanStore, query *LegacyBasketPlanQuery) []*LegacyBasketPlan {
	return query.Apply(store.List())
}

func MergeLegacyBasketPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// LegacyBasketPlanBudgetFit counts how many amounts fit in a budget of 57947.0, in order.
func LegacyBasketPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57947.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
