// Package entry holds the seasonal uplift entry records of insights's uplift work, and the rules, stores, and
// calculations around them.
package entry

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalUpliftEntryStatus where a seasonal uplift entry is in its life cycle.
type SeasonalUpliftEntryStatus string

const (
	SeasonalUpliftEntryStatusOpen     SeasonalUpliftEntryStatus = "open"
	SeasonalUpliftEntryStatusInReview SeasonalUpliftEntryStatus = "in_review"
	SeasonalUpliftEntryStatusResolved SeasonalUpliftEntryStatus = "resolved"
	SeasonalUpliftEntryStatusReopened SeasonalUpliftEntryStatus = "reopened"
	SeasonalUpliftEntryStatusArchived SeasonalUpliftEntryStatus = "archived"
)

// SeasonalUpliftEntry is a seasonal uplift entry as the uplift team keeps it.
type SeasonalUpliftEntry struct {
	Code        string
	Label       string
	StoreID     string
	Ceiling     float64
	Timezone    string
	BatchSize   int
	Description string
	Attributes  map[string]string
	ListPrice   float64
	Status      SeasonalUpliftEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalUpliftEntry) IsTerminal() bool {
	switch s.Status {
	case SeasonalUpliftEntryStatusArchived:
		return true
	}
	return false
}

func (s *SeasonalUpliftEntry) CanMoveTo(next SeasonalUpliftEntryStatus) bool {
	switch s.Status {
	case SeasonalUpliftEntryStatusOpen:
		return next == SeasonalUpliftEntryStatusResolved || next == SeasonalUpliftEntryStatusArchived
	case SeasonalUpliftEntryStatusInReview:
		return next == SeasonalUpliftEntryStatusResolved
	case SeasonalUpliftEntryStatusResolved:
		return next == SeasonalUpliftEntryStatusReopened || next == SeasonalUpliftEntryStatusArchived
	case SeasonalUpliftEntryStatusReopened:
		return next == SeasonalUpliftEntryStatusArchived
	}
	return false
}

func (s *SeasonalUpliftEntry) MoveTo(next SeasonalUpliftEntryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal uplift entry %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalUpliftEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seasonal uplift entry", s.Code)
}

func (s *SeasonalUpliftEntry) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SeasonalUpliftEntry) ProjectedExposure() float64 {
	return math.Round(float64(s.BatchSize)*s.ListPrice*100) / 100
}

func (s *SeasonalUpliftEntry) Copy() *SeasonalUpliftEntry {
	return &SeasonalUpliftEntry{
		Code:        s.Code,
		Label:       s.Label,
		StoreID:     s.StoreID,
		Ceiling:     s.Ceiling,
		Timezone:    s.Timezone,
		BatchSize:   s.BatchSize,
		Description: s.Description,
		Attributes:  s.Attributes,
		ListPrice:   s.ListPrice,
		Status:      s.Status,
	}
}

func (s *SeasonalUpliftEntry) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalUpliftEntry starts a seasonal uplift entry in status open.
func NewSeasonalUpliftEntry(code string, label string) *SeasonalUpliftEntry {
	return &SeasonalUpliftEntry{
		Code:        code,
		Label:       label,
		StoreID:     "",
		Ceiling:     0.0,
		Timezone:    "",
		BatchSize:   0,
		Description: "",
		Attributes:  map[string]string{},
		ListPrice:   0.0,
		Status:      SeasonalUpliftEntryStatusOpen,
	}
}

// SeasonalUpliftEntryStore keeps seasonal uplift entries by code.
type SeasonalUpliftEntryStore interface {
	Find(code string) (*SeasonalUpliftEntry, bool)
	Save(item *SeasonalUpliftEntry)
	Remove(code string) bool
	List() []*SeasonalUpliftEntry
}

// MemorySeasonalUpliftEntryStore keeps records in memory, in the order they were first saved.
type MemorySeasonalUpliftEntryStore struct {
	Items map[string]*SeasonalUpliftEntry
	Order []string
}

var _ SeasonalUpliftEntryStore = (*MemorySeasonalUpliftEntryStore)(nil)

func (m *MemorySeasonalUpliftEntryStore) Find(code string) (*SeasonalUpliftEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalUpliftEntryStore) Save(item *SeasonalUpliftEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalUpliftEntryStore) Remove(code string) bool {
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

func (m *MemorySeasonalUpliftEntryStore) List() []*SeasonalUpliftEntry {
	out := []*SeasonalUpliftEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalUpliftEntryStore() SeasonalUpliftEntryStore {
	return &MemorySeasonalUpliftEntryStore{Items: map[string]*SeasonalUpliftEntry{}, Order: []string{}}
}

// CachedSeasonalUpliftEntryStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalUpliftEntryStore struct {
	Inner  SeasonalUpliftEntryStore
	Cache  *cache.TTLCache[*SeasonalUpliftEntry]
	Hits   int
	Misses int
}

var _ SeasonalUpliftEntryStore = (*CachedSeasonalUpliftEntryStore)(nil)

func (c *CachedSeasonalUpliftEntryStore) Find(code string) (*SeasonalUpliftEntry, bool) {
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

func (c *CachedSeasonalUpliftEntryStore) Save(item *SeasonalUpliftEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalUpliftEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalUpliftEntryStore) List() []*SeasonalUpliftEntry {
	return c.Inner.List()
}

func NewCachedSeasonalUpliftEntryStore(inner SeasonalUpliftEntryStore, ttl int, clockValue clock.Clock) SeasonalUpliftEntryStore {
	return &CachedSeasonalUpliftEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalUpliftEntry](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalUpliftEntryQuery selects seasonal uplift entries. Empty fields match all.
type SeasonalUpliftEntryQuery struct {
	Label        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *SeasonalUpliftEntryQuery) Matches(item *SeasonalUpliftEntry) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalUpliftEntryQuery) Apply(items []*SeasonalUpliftEntry) []*SeasonalUpliftEntry {
	matched := collections.Filter(items, func(candidate *SeasonalUpliftEntry) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalUpliftEntries(store SeasonalUpliftEntryStore, query *SeasonalUpliftEntryQuery) []*SeasonalUpliftEntry {
	return query.Apply(store.List())
}

// ProbeSeasonalUpliftEntry runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalUpliftEntry() int {
	policy := retry.DefaultPolicy("seasonal-uplift-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SeasonalUpliftEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SeasonalUpliftEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// SeasonalUpliftEntryBudgetFit counts how many amounts fit in a budget of 41213.0, in order.
func SeasonalUpliftEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41213.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
