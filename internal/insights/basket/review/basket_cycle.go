package review

import (
	"fmt"
	"math"
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketCycleStatus where a basket cycle is in its life cycle.
type BasketCycleStatus string

const (
	BasketCycleStatusOpen     BasketCycleStatus = "open"
	BasketCycleStatusInReview BasketCycleStatus = "in_review"
	BasketCycleStatusResolved BasketCycleStatus = "resolved"
	BasketCycleStatusReopened BasketCycleStatus = "reopened"
	BasketCycleStatusArchived BasketCycleStatus = "archived"
)

// BasketCycle is a basket cycle as the basket team keeps it.
type BasketCycle struct {
	Code         string
	Name         string
	PackSize     int
	Tags         []string
	LeadTimeDays int
	TaxCode      string
	Retries      int
	Checksum     string
	Attempts     int
	Status       BasketCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketCycle) IsTerminal() bool {
	switch b.Status {
	case BasketCycleStatusArchived:
		return true
	}
	return false
}

func (b *BasketCycle) CanMoveTo(next BasketCycleStatus) bool {
	switch b.Status {
	case BasketCycleStatusOpen:
		return next == BasketCycleStatusResolved
	case BasketCycleStatusInReview:
		switch next {
		case BasketCycleStatusResolved:
			return true
		}
		return false
	case BasketCycleStatusResolved:
		switch next {
		case BasketCycleStatusReopened, BasketCycleStatusArchived:
			return true
		}
		return false
	case BasketCycleStatusReopened:
		switch next {
		case BasketCycleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (b *BasketCycle) MoveTo(next BasketCycleStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket cycle %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketCycle) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Name)
}

func (b *BasketCycle) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BasketCycle) AdjustedLoad() float64 {
	return math.Round(float64(b.PackSize)*float64(b.Attempts)*100) / 100
}

func (b *BasketCycle) Copy() *BasketCycle {
	return &BasketCycle{
		Code:         b.Code,
		Name:         b.Name,
		PackSize:     b.PackSize,
		Tags:         b.Tags,
		LeadTimeDays: b.LeadTimeDays,
		TaxCode:      b.TaxCode,
		Retries:      b.Retries,
		Checksum:     b.Checksum,
		Attempts:     b.Attempts,
		Status:       b.Status,
	}
}

func (b *BasketCycle) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketCycle starts a basket cycle in status open.
func NewBasketCycle(code string, name string) *BasketCycle {
	return &BasketCycle{
		Code:         code,
		Name:         name,
		PackSize:     0,
		Tags:         []string{},
		LeadTimeDays: 0,
		TaxCode:      "",
		Retries:      0,
		Checksum:     "",
		Attempts:     0,
		Status:       BasketCycleStatusOpen,
	}
}

// BasketCycleStore keeps basket cycles by code.
type BasketCycleStore interface {
	Find(code string) (*BasketCycle, bool)
	Save(item *BasketCycle)
	Remove(code string) bool
	List() []*BasketCycle
}

// MemoryBasketCycleStore keeps records in memory, in the order they were first saved.
type MemoryBasketCycleStore struct {
	Items map[string]*BasketCycle
	Order []string
}

var _ BasketCycleStore = (*MemoryBasketCycleStore)(nil)

func (m *MemoryBasketCycleStore) Find(code string) (*BasketCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketCycleStore) Save(item *BasketCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketCycleStore) Remove(code string) bool {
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

func (m *MemoryBasketCycleStore) List() []*BasketCycle {
	out := []*BasketCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketCycleStore() BasketCycleStore {
	return &MemoryBasketCycleStore{Items: map[string]*BasketCycle{}, Order: []string{}}
}

// CachedBasketCycleStore serves reads from a short-lived cache in front of another store.
type CachedBasketCycleStore struct {
	Inner  BasketCycleStore
	Cache  *cache.TTLCache[*BasketCycle]
	Hits   int
	Misses int
}

var _ BasketCycleStore = (*CachedBasketCycleStore)(nil)

func (c *CachedBasketCycleStore) Find(code string) (*BasketCycle, bool) {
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

func (c *CachedBasketCycleStore) Save(item *BasketCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketCycleStore) List() []*BasketCycle {
	return c.Inner.List()
}

func NewCachedBasketCycleStore(inner BasketCycleStore, ttl int, clockValue clock.Clock) BasketCycleStore {
	return &CachedBasketCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketCycleQuery selects basket cycles. Empty fields match all.
type BasketCycleQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (b *BasketCycleQuery) Matches(item *BasketCycle) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Retries < b.MinRetries {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketCycleQuery) Apply(items []*BasketCycle) []*BasketCycle {
	matched := collections.Filter(items, func(candidate *BasketCycle) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketCycles(store BasketCycleStore, query *BasketCycleQuery) []*BasketCycle {
	return query.Apply(store.List())
}

// ClassifyBasketCycle names the band a basket cycle score falls in.
func ClassifyBasketCycle(score float64) string {
	if score < 46.5 {
		return "elevated"
	}
	if score < 49.9 {
		return "medium"
	}
	if score < 87.7 {
		return "minimal"
	}
	return "watch"
}

func MergeBasketCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func BasketCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
