package reserverecord

import (
	"fmt"
	"math"
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedClickReserveLedgerStatus where a batched click reserve ledger is in its life cycle.
type BatchedClickReserveLedgerStatus string

const (
	BatchedClickReserveLedgerStatusRequested BatchedClickReserveLedgerStatus = "requested"
	BatchedClickReserveLedgerStatusGranted   BatchedClickReserveLedgerStatus = "granted"
	BatchedClickReserveLedgerStatusRevoked   BatchedClickReserveLedgerStatus = "revoked"
	BatchedClickReserveLedgerStatusExpired   BatchedClickReserveLedgerStatus = "expired"
)

// BatchedClickReserveLedger is the record of a batched click reserve ledger and its current status.
type BatchedClickReserveLedger struct {
	Code      string
	Name      string
	SKU       string
	BatchSize int
	Rate      float64
	Score     float64
	Aisle     string
	Revision  int
	ShelfCode string
	Status    BatchedClickReserveLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedClickReserveLedger) IsTerminal() bool {
	switch b.Status {
	case BatchedClickReserveLedgerStatusExpired:
		return true
	}
	return false
}

func (b *BatchedClickReserveLedger) CanMoveTo(next BatchedClickReserveLedgerStatus) bool {
	switch b.Status {
	case BatchedClickReserveLedgerStatusRequested:
		switch next {
		case BatchedClickReserveLedgerStatusExpired:
			return true
		}
		return false
	case BatchedClickReserveLedgerStatusGranted:
		return next == BatchedClickReserveLedgerStatusRevoked
	case BatchedClickReserveLedgerStatusRevoked:
		return next == BatchedClickReserveLedgerStatusExpired
	}
	return false
}

func (b *BatchedClickReserveLedger) MoveTo(next BatchedClickReserveLedgerStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched click reserve ledger %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Revision += 1
	return nil
}

func (b *BatchedClickReserveLedger) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Name)
}

func (b *BatchedClickReserveLedger) ProjectedTotal() float64 {
	return math.Round((b.Rate+float64(b.BatchSize))*100) / 100
}

func (b *BatchedClickReserveLedger) Copy() *BatchedClickReserveLedger {
	return &BatchedClickReserveLedger{
		Code:      b.Code,
		Name:      b.Name,
		SKU:       b.SKU,
		BatchSize: b.BatchSize,
		Rate:      b.Rate,
		Score:     b.Score,
		Aisle:     b.Aisle,
		Revision:  b.Revision,
		ShelfCode: b.ShelfCode,
		Status:    b.Status,
	}
}

func (b *BatchedClickReserveLedger) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedClickReserveLedger starts a batched click reserve ledger in status requested.
func NewBatchedClickReserveLedger(code string, name string) *BatchedClickReserveLedger {
	return &BatchedClickReserveLedger{
		Code:      code,
		Name:      name,
		SKU:       "",
		BatchSize: 0,
		Rate:      0.0,
		Score:     0.0,
		Aisle:     "",
		Revision:  0,
		ShelfCode: "",
		Status:    BatchedClickReserveLedgerStatusRequested,
	}
}

// BatchedClickReserveLedgerStore keeps batched click reserve ledgers by code.
type BatchedClickReserveLedgerStore interface {
	Find(code string) (*BatchedClickReserveLedger, bool)
	Save(item *BatchedClickReserveLedger)
	Remove(code string) bool
	List() []*BatchedClickReserveLedger
}

// MemoryBatchedClickReserveLedgerStore keeps records in memory, in the order they were first saved.
type MemoryBatchedClickReserveLedgerStore struct {
	Items map[string]*BatchedClickReserveLedger
	Order []string
}

var _ BatchedClickReserveLedgerStore = (*MemoryBatchedClickReserveLedgerStore)(nil)

func (m *MemoryBatchedClickReserveLedgerStore) Find(code string) (*BatchedClickReserveLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedClickReserveLedgerStore) Save(item *BatchedClickReserveLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedClickReserveLedgerStore) Remove(code string) bool {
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

func (m *MemoryBatchedClickReserveLedgerStore) List() []*BatchedClickReserveLedger {
	out := []*BatchedClickReserveLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedClickReserveLedgerStore() BatchedClickReserveLedgerStore {
	return &MemoryBatchedClickReserveLedgerStore{
		Items: map[string]*BatchedClickReserveLedger{},
		Order: []string{},
	}
}

// CachedBatchedClickReserveLedgerStore serves reads from a short-lived cache in front of another store.
type CachedBatchedClickReserveLedgerStore struct {
	Inner  BatchedClickReserveLedgerStore
	Cache  *cache.TTLCache[*BatchedClickReserveLedger]
	Hits   int
	Misses int
}

var _ BatchedClickReserveLedgerStore = (*CachedBatchedClickReserveLedgerStore)(nil)

func (c *CachedBatchedClickReserveLedgerStore) Find(code string) (*BatchedClickReserveLedger, bool) {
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

func (c *CachedBatchedClickReserveLedgerStore) Save(item *BatchedClickReserveLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedClickReserveLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedClickReserveLedgerStore) List() []*BatchedClickReserveLedger {
	return c.Inner.List()
}

func NewCachedBatchedClickReserveLedgerStore(inner BatchedClickReserveLedgerStore, ttl int, clockValue clock.Clock) BatchedClickReserveLedgerStore {
	return &CachedBatchedClickReserveLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedClickReserveLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedClickReserveLedgerQuery selects batched click reserve ledgers. Empty fields match all.
type BatchedClickReserveLedgerQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (b *BatchedClickReserveLedgerQuery) Matches(item *BatchedClickReserveLedger) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.Score < b.MinScore {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedClickReserveLedgerQuery) Apply(items []*BatchedClickReserveLedger) []*BatchedClickReserveLedger {
	matched := collections.Filter(items, func(candidate *BatchedClickReserveLedger) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedClickReserveLedgers(store BatchedClickReserveLedgerStore, query *BatchedClickReserveLedgerQuery) []*BatchedClickReserveLedger {
	return query.Apply(store.List())
}

// BatchedClickReserveLedgerBudgetFit counts how many amounts fit in a budget of 43996.0, in order.
func BatchedClickReserveLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43996.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedClickReserveLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
