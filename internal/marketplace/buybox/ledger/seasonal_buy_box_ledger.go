// Package ledger holds the seasonal buy box ledger records of marketplace's buy box work, and the rules,
// stores, and calculations around them.
package ledger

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

// SeasonalBuyBoxLedgerStatus where a seasonal buy box ledger is in its life cycle.
type SeasonalBuyBoxLedgerStatus string

const (
	SeasonalBuyBoxLedgerStatusDraft     SeasonalBuyBoxLedgerStatus = "draft"
	SeasonalBuyBoxLedgerStatusPending   SeasonalBuyBoxLedgerStatus = "pending"
	SeasonalBuyBoxLedgerStatusActive    SeasonalBuyBoxLedgerStatus = "active"
	SeasonalBuyBoxLedgerStatusSuspended SeasonalBuyBoxLedgerStatus = "suspended"
	SeasonalBuyBoxLedgerStatusClosed    SeasonalBuyBoxLedgerStatus = "closed"
)

// SeasonalBuyBoxLedger is the record of a seasonal buy box ledger and its current status.
type SeasonalBuyBoxLedger struct {
	Code      string
	Title     string
	Notes     string
	Revision  int
	Phone     string
	Minimum   float64
	Attempts  int
	ListPrice float64
	Capacity  int
	EndsAt    int
	ShelfCode string
	Status    SeasonalBuyBoxLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalBuyBoxLedger) IsTerminal() bool {
	switch s.Status {
	case SeasonalBuyBoxLedgerStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalBuyBoxLedger) CanMoveTo(next SeasonalBuyBoxLedgerStatus) bool {
	switch s.Status {
	case SeasonalBuyBoxLedgerStatusDraft:
		switch next {
		case SeasonalBuyBoxLedgerStatusClosed:
			return true
		}
		return false
	case SeasonalBuyBoxLedgerStatusPending:
		switch next {
		case SeasonalBuyBoxLedgerStatusSuspended, SeasonalBuyBoxLedgerStatusClosed:
			return true
		}
		return false
	case SeasonalBuyBoxLedgerStatusActive:
		return next == SeasonalBuyBoxLedgerStatusSuspended || next == SeasonalBuyBoxLedgerStatusClosed
	case SeasonalBuyBoxLedgerStatusSuspended:
		switch next {
		case SeasonalBuyBoxLedgerStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalBuyBoxLedger) MoveTo(next SeasonalBuyBoxLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal buy box ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *SeasonalBuyBoxLedger) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SeasonalBuyBoxLedger) NetVolume() float64 {
	return math.Round((float64(s.Attempts)-float64(s.Revision))*100) / 100
}

func (s *SeasonalBuyBoxLedger) Copy() *SeasonalBuyBoxLedger {
	return &SeasonalBuyBoxLedger{
		Code:      s.Code,
		Title:     s.Title,
		Notes:     s.Notes,
		Revision:  s.Revision,
		Phone:     s.Phone,
		Minimum:   s.Minimum,
		Attempts:  s.Attempts,
		ListPrice: s.ListPrice,
		Capacity:  s.Capacity,
		EndsAt:    s.EndsAt,
		ShelfCode: s.ShelfCode,
		Status:    s.Status,
	}
}

func (s *SeasonalBuyBoxLedger) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSeasonalBuyBoxLedger starts a seasonal buy box ledger in status draft.
func NewSeasonalBuyBoxLedger(code string, title string) *SeasonalBuyBoxLedger {
	return &SeasonalBuyBoxLedger{
		Code:      code,
		Title:     title,
		Notes:     "",
		Revision:  0,
		Phone:     "",
		Minimum:   0.0,
		Attempts:  0,
		ListPrice: 0.0,
		Capacity:  0,
		EndsAt:    0,
		ShelfCode: "",
		Status:    SeasonalBuyBoxLedgerStatusDraft,
	}
}

// SeasonalBuyBoxLedgerStore keeps seasonal buy box ledgers by code.
type SeasonalBuyBoxLedgerStore interface {
	Find(code string) (*SeasonalBuyBoxLedger, bool)
	Save(item *SeasonalBuyBoxLedger)
	Remove(code string) bool
	List() []*SeasonalBuyBoxLedger
}

// MemorySeasonalBuyBoxLedgerStore keeps records in memory, in the order they were first saved.
type MemorySeasonalBuyBoxLedgerStore struct {
	Items map[string]*SeasonalBuyBoxLedger
	Order []string
}

var _ SeasonalBuyBoxLedgerStore = (*MemorySeasonalBuyBoxLedgerStore)(nil)

func (m *MemorySeasonalBuyBoxLedgerStore) Find(code string) (*SeasonalBuyBoxLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalBuyBoxLedgerStore) Save(item *SeasonalBuyBoxLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalBuyBoxLedgerStore) Remove(code string) bool {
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

func (m *MemorySeasonalBuyBoxLedgerStore) List() []*SeasonalBuyBoxLedger {
	out := []*SeasonalBuyBoxLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalBuyBoxLedgerStore() SeasonalBuyBoxLedgerStore {
	return &MemorySeasonalBuyBoxLedgerStore{Items: map[string]*SeasonalBuyBoxLedger{}, Order: []string{}}
}

// CachedSeasonalBuyBoxLedgerStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalBuyBoxLedgerStore struct {
	Inner  SeasonalBuyBoxLedgerStore
	Cache  *cache.TTLCache[*SeasonalBuyBoxLedger]
	Hits   int
	Misses int
}

var _ SeasonalBuyBoxLedgerStore = (*CachedSeasonalBuyBoxLedgerStore)(nil)

func (c *CachedSeasonalBuyBoxLedgerStore) Find(code string) (*SeasonalBuyBoxLedger, bool) {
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

func (c *CachedSeasonalBuyBoxLedgerStore) Save(item *SeasonalBuyBoxLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalBuyBoxLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalBuyBoxLedgerStore) List() []*SeasonalBuyBoxLedger {
	return c.Inner.List()
}

func NewCachedSeasonalBuyBoxLedgerStore(inner SeasonalBuyBoxLedgerStore, ttl int, clockValue clock.Clock) SeasonalBuyBoxLedgerStore {
	return &CachedSeasonalBuyBoxLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalBuyBoxLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalBuyBoxLedgerQuery selects seasonal buy box ledgers. Empty fields match all.
type SeasonalBuyBoxLedgerQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *SeasonalBuyBoxLedgerQuery) Matches(item *SeasonalBuyBoxLedger) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalBuyBoxLedgerQuery) Apply(items []*SeasonalBuyBoxLedger) []*SeasonalBuyBoxLedger {
	matched := collections.Filter(items, func(candidate *SeasonalBuyBoxLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalBuyBoxLedgers(store SeasonalBuyBoxLedgerStore, query *SeasonalBuyBoxLedgerQuery) []*SeasonalBuyBoxLedger {
	return query.Apply(store.List())
}

// ClassifySeasonalBuyBoxLedger names the band a seasonal buy box ledger score falls in.
func ClassifySeasonalBuyBoxLedger(score float64) string {
	if score < 3.7 {
		return "elevated"
	}
	if score < 87.9 {
		return "minimal"
	}
	return "medium"
}

func MergeSeasonalBuyBoxLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSeasonalBuyBoxLedger runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalBuyBoxLedger() int {
	policy := retry.DefaultPolicy("seasonal-buy-box-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SeasonalBuyBoxLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
