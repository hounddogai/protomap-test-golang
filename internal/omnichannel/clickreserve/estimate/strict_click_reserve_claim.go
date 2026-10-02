package estimate

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictClickReserveClaimStatus where a strict click reserve claim is in its life cycle.
type StrictClickReserveClaimStatus string

const (
	StrictClickReserveClaimStatusPlanned    StrictClickReserveClaimStatus = "planned"
	StrictClickReserveClaimStatusScheduled  StrictClickReserveClaimStatus = "scheduled"
	StrictClickReserveClaimStatusInProgress StrictClickReserveClaimStatus = "in_progress"
	StrictClickReserveClaimStatusCompleted  StrictClickReserveClaimStatus = "completed"
	StrictClickReserveClaimStatusCancelled  StrictClickReserveClaimStatus = "cancelled"
)

// StrictClickReserveClaim is a strict click reserve claim. Its code is unique within a tenant.
type StrictClickReserveClaim struct {
	Code     string
	Name     string
	Limit    int
	Maximum  float64
	Retries  int
	Aisle    string
	Active   bool
	StartsAt int
	Version  int
	Status   StrictClickReserveClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictClickReserveClaim) IsTerminal() bool {
	switch s.Status {
	case StrictClickReserveClaimStatusCancelled:
		return true
	}
	return false
}

func (s *StrictClickReserveClaim) CanMoveTo(next StrictClickReserveClaimStatus) bool {
	switch s.Status {
	case StrictClickReserveClaimStatusPlanned:
		return next == StrictClickReserveClaimStatusScheduled || next == StrictClickReserveClaimStatusInProgress
	case StrictClickReserveClaimStatusScheduled:
		return next == StrictClickReserveClaimStatusCompleted || next == StrictClickReserveClaimStatusCancelled
	case StrictClickReserveClaimStatusInProgress:
		return next == StrictClickReserveClaimStatusCompleted
	case StrictClickReserveClaimStatusCompleted:
		switch next {
		case StrictClickReserveClaimStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *StrictClickReserveClaim) MoveTo(next StrictClickReserveClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict click reserve claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *StrictClickReserveClaim) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *StrictClickReserveClaim) ProjectedTotal() float64 {
	return math.Round(s.Maximum*float64(s.Retries)*100) / 100
}

func (s *StrictClickReserveClaim) Copy() *StrictClickReserveClaim {
	return &StrictClickReserveClaim{
		Code:     s.Code,
		Name:     s.Name,
		Limit:    s.Limit,
		Maximum:  s.Maximum,
		Retries:  s.Retries,
		Aisle:    s.Aisle,
		Active:   s.Active,
		StartsAt: s.StartsAt,
		Version:  s.Version,
		Status:   s.Status,
	}
}

func (s *StrictClickReserveClaim) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictClickReserveClaim starts a strict click reserve claim in status planned.
func NewStrictClickReserveClaim(code string, name string) *StrictClickReserveClaim {
	return &StrictClickReserveClaim{
		Code:     code,
		Name:     name,
		Limit:    0,
		Maximum:  0.0,
		Retries:  0,
		Aisle:    "",
		Active:   false,
		StartsAt: 0,
		Version:  0,
		Status:   StrictClickReserveClaimStatusPlanned,
	}
}

// StrictClickReserveClaimStore keeps strict click reserve claims by code.
type StrictClickReserveClaimStore interface {
	Find(code string) (*StrictClickReserveClaim, bool)
	Save(item *StrictClickReserveClaim)
	Remove(code string) bool
	List() []*StrictClickReserveClaim
}

// MemoryStrictClickReserveClaimStore keeps records in memory, in the order they were first saved.
type MemoryStrictClickReserveClaimStore struct {
	Items map[string]*StrictClickReserveClaim
	Order []string
}

var _ StrictClickReserveClaimStore = (*MemoryStrictClickReserveClaimStore)(nil)

func (m *MemoryStrictClickReserveClaimStore) Find(code string) (*StrictClickReserveClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictClickReserveClaimStore) Save(item *StrictClickReserveClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictClickReserveClaimStore) Remove(code string) bool {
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

func (m *MemoryStrictClickReserveClaimStore) List() []*StrictClickReserveClaim {
	out := []*StrictClickReserveClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictClickReserveClaimStore() StrictClickReserveClaimStore {
	return &MemoryStrictClickReserveClaimStore{Items: map[string]*StrictClickReserveClaim{}, Order: []string{}}
}

// CachedStrictClickReserveClaimStore serves reads from a short-lived cache in front of another store.
type CachedStrictClickReserveClaimStore struct {
	Inner  StrictClickReserveClaimStore
	Cache  *cache.TTLCache[*StrictClickReserveClaim]
	Hits   int
	Misses int
}

var _ StrictClickReserveClaimStore = (*CachedStrictClickReserveClaimStore)(nil)

func (c *CachedStrictClickReserveClaimStore) Find(code string) (*StrictClickReserveClaim, bool) {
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

func (c *CachedStrictClickReserveClaimStore) Save(item *StrictClickReserveClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictClickReserveClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictClickReserveClaimStore) List() []*StrictClickReserveClaim {
	return c.Inner.List()
}

func NewCachedStrictClickReserveClaimStore(inner StrictClickReserveClaimStore, ttl int, clockValue clock.Clock) StrictClickReserveClaimStore {
	return &CachedStrictClickReserveClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictClickReserveClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictClickReserveClaimQuery selects strict click reserve claims. Empty fields match all.
type StrictClickReserveClaimQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *StrictClickReserveClaimQuery) Matches(item *StrictClickReserveClaim) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictClickReserveClaimQuery) Apply(items []*StrictClickReserveClaim) []*StrictClickReserveClaim {
	matched := collections.Filter(items, func(candidate *StrictClickReserveClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictClickReserveClaims(store StrictClickReserveClaimStore, query *StrictClickReserveClaimQuery) []*StrictClickReserveClaim {
	return query.Apply(store.List())
}

// StrictClickReserveClaimBudgetFit counts how many amounts fit in a budget of 91718.0, in order.
func StrictClickReserveClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91718.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeStrictClickReserveClaim runs the default retry policy against a probe that succeeds late.
func ProbeStrictClickReserveClaim() int {
	policy := retry.DefaultPolicy("strict-click-reserve-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
