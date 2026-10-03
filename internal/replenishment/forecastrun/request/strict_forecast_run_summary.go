package request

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

// StrictForecastRunSummaryStatus where a strict forecast run summary is in its life cycle.
type StrictForecastRunSummaryStatus string

const (
	StrictForecastRunSummaryStatusNew     StrictForecastRunSummaryStatus = "new"
	StrictForecastRunSummaryStatusQueued  StrictForecastRunSummaryStatus = "queued"
	StrictForecastRunSummaryStatusRunning StrictForecastRunSummaryStatus = "running"
	StrictForecastRunSummaryStatusDone    StrictForecastRunSummaryStatus = "done"
	StrictForecastRunSummaryStatusFailed  StrictForecastRunSummaryStatus = "failed"
)

// StrictForecastRunSummary is the record of a strict forecast run summary and its current status.
type StrictForecastRunSummary struct {
	Code        string
	Name        string
	Revision    int
	Checksum    string
	Pinned      bool
	UpdatedAt   int
	Description string
	Brand       string
	Limit       int
	SKU         string
	Status      StrictForecastRunSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictForecastRunSummary) IsTerminal() bool {
	switch s.Status {
	case StrictForecastRunSummaryStatusFailed:
		return true
	}
	return false
}

func (s *StrictForecastRunSummary) CanMoveTo(next StrictForecastRunSummaryStatus) bool {
	switch s.Status {
	case StrictForecastRunSummaryStatusNew:
		return next == StrictForecastRunSummaryStatusFailed
	case StrictForecastRunSummaryStatusQueued:
		switch next {
		case StrictForecastRunSummaryStatusDone, StrictForecastRunSummaryStatusFailed:
			return true
		}
		return false
	case StrictForecastRunSummaryStatusRunning:
		switch next {
		case StrictForecastRunSummaryStatusFailed:
			return true
		}
		return false
	case StrictForecastRunSummaryStatusDone:
		switch next {
		case StrictForecastRunSummaryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *StrictForecastRunSummary) MoveTo(next StrictForecastRunSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict forecast run summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *StrictForecastRunSummary) Label() string {
	return fmt.Sprintf("%v %v", "strict forecast run summary", s.Code)
}

func (s *StrictForecastRunSummary) NetTotal() float64 {
	return math.Round((float64(s.Revision)-float64(s.UpdatedAt))*100) / 100
}

func (s *StrictForecastRunSummary) Copy() *StrictForecastRunSummary {
	return &StrictForecastRunSummary{
		Code:        s.Code,
		Name:        s.Name,
		Revision:    s.Revision,
		Checksum:    s.Checksum,
		Pinned:      s.Pinned,
		UpdatedAt:   s.UpdatedAt,
		Description: s.Description,
		Brand:       s.Brand,
		Limit:       s.Limit,
		SKU:         s.SKU,
		Status:      s.Status,
	}
}

func (s *StrictForecastRunSummary) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictForecastRunSummary starts a strict forecast run summary in status new.
func NewStrictForecastRunSummary(code string, name string) *StrictForecastRunSummary {
	return &StrictForecastRunSummary{
		Code:        code,
		Name:        name,
		Revision:    0,
		Checksum:    "",
		Pinned:      false,
		UpdatedAt:   0,
		Description: "",
		Brand:       "",
		Limit:       0,
		SKU:         "",
		Status:      StrictForecastRunSummaryStatusNew,
	}
}

// StrictForecastRunSummaryStore keeps strict forecast run summaries by code.
type StrictForecastRunSummaryStore interface {
	Find(code string) (*StrictForecastRunSummary, bool)
	Save(item *StrictForecastRunSummary)
	Remove(code string) bool
	List() []*StrictForecastRunSummary
}

// MemoryStrictForecastRunSummaryStore keeps records in memory, in the order they were first saved.
type MemoryStrictForecastRunSummaryStore struct {
	Items map[string]*StrictForecastRunSummary
	Order []string
}

var _ StrictForecastRunSummaryStore = (*MemoryStrictForecastRunSummaryStore)(nil)

func (m *MemoryStrictForecastRunSummaryStore) Find(code string) (*StrictForecastRunSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictForecastRunSummaryStore) Save(item *StrictForecastRunSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictForecastRunSummaryStore) Remove(code string) bool {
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

func (m *MemoryStrictForecastRunSummaryStore) List() []*StrictForecastRunSummary {
	out := []*StrictForecastRunSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictForecastRunSummaryStore() StrictForecastRunSummaryStore {
	return &MemoryStrictForecastRunSummaryStore{
		Items: map[string]*StrictForecastRunSummary{},
		Order: []string{},
	}
}

// CachedStrictForecastRunSummaryStore serves reads from a short-lived cache in front of another store.
type CachedStrictForecastRunSummaryStore struct {
	Inner  StrictForecastRunSummaryStore
	Cache  *cache.TTLCache[*StrictForecastRunSummary]
	Hits   int
	Misses int
}

var _ StrictForecastRunSummaryStore = (*CachedStrictForecastRunSummaryStore)(nil)

func (c *CachedStrictForecastRunSummaryStore) Find(code string) (*StrictForecastRunSummary, bool) {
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

func (c *CachedStrictForecastRunSummaryStore) Save(item *StrictForecastRunSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictForecastRunSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictForecastRunSummaryStore) List() []*StrictForecastRunSummary {
	return c.Inner.List()
}

func NewCachedStrictForecastRunSummaryStore(inner StrictForecastRunSummaryStore, ttl int, clockValue clock.Clock) StrictForecastRunSummaryStore {
	return &CachedStrictForecastRunSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictForecastRunSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictForecastRunSummaryQuery selects strict forecast run summaries. Empty fields match all.
type StrictForecastRunSummaryQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *StrictForecastRunSummaryQuery) Matches(item *StrictForecastRunSummary) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictForecastRunSummaryQuery) Apply(items []*StrictForecastRunSummary) []*StrictForecastRunSummary {
	matched := collections.Filter(items, func(candidate *StrictForecastRunSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictForecastRunSummaries(store StrictForecastRunSummaryStore, query *StrictForecastRunSummaryQuery) []*StrictForecastRunSummary {
	return query.Apply(store.List())
}

// StrictForecastRunSummaryBudgetFit counts how many amounts fit in a budget of 20489.0, in order.
func StrictForecastRunSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20489.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeStrictForecastRunSummary runs the default retry policy against a probe that succeeds late.
func ProbeStrictForecastRunSummary() int {
	policy := retry.DefaultPolicy("strict-forecast-run-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictForecastRunSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func StrictForecastRunSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
