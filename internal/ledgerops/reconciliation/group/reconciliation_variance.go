package group

import (
	"fmt"
	"math"
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationVarianceStatus where a reconciliation variance is in its life cycle.
type ReconciliationVarianceStatus string

const (
	ReconciliationVarianceStatusPlanned    ReconciliationVarianceStatus = "planned"
	ReconciliationVarianceStatusScheduled  ReconciliationVarianceStatus = "scheduled"
	ReconciliationVarianceStatusInProgress ReconciliationVarianceStatus = "in_progress"
	ReconciliationVarianceStatusCompleted  ReconciliationVarianceStatus = "completed"
	ReconciliationVarianceStatusCancelled  ReconciliationVarianceStatus = "cancelled"
)

// ReconciliationVariance is the record of a reconciliation variance and its current status.
type ReconciliationVariance struct {
	Code        string
	Title       string
	Margin      float64
	Description string
	Version     int
	Status      ReconciliationVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationVariance) IsTerminal() bool {
	switch r.Status {
	case ReconciliationVarianceStatusCancelled:
		return true
	}
	return false
}

func (r *ReconciliationVariance) CanMoveTo(next ReconciliationVarianceStatus) bool {
	switch r.Status {
	case ReconciliationVarianceStatusPlanned:
		return next == ReconciliationVarianceStatusScheduled || next == ReconciliationVarianceStatusCancelled
	case ReconciliationVarianceStatusScheduled:
		return next == ReconciliationVarianceStatusInProgress || next == ReconciliationVarianceStatusCancelled
	case ReconciliationVarianceStatusInProgress:
		switch next {
		case ReconciliationVarianceStatusCompleted, ReconciliationVarianceStatusCancelled:
			return true
		}
		return false
	case ReconciliationVarianceStatusCompleted:
		switch next {
		case ReconciliationVarianceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationVariance) MoveTo(next ReconciliationVarianceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation variance %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *ReconciliationVariance) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *ReconciliationVariance) EffectiveExposure() float64 {
	return math.Round((r.Margin-float64(r.Version))*100) / 100
}

func (r *ReconciliationVariance) Copy() *ReconciliationVariance {
	return &ReconciliationVariance{
		Code:        r.Code,
		Title:       r.Title,
		Margin:      r.Margin,
		Description: r.Description,
		Version:     r.Version,
		Status:      r.Status,
	}
}

func (r *ReconciliationVariance) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewReconciliationVariance starts a reconciliation variance in status planned.
func NewReconciliationVariance(code string, title string) *ReconciliationVariance {
	return &ReconciliationVariance{
		Code:        code,
		Title:       title,
		Margin:      0.0,
		Description: "",
		Version:     0,
		Status:      ReconciliationVarianceStatusPlanned,
	}
}

// ReconciliationVarianceStore keeps reconciliation variances by code.
type ReconciliationVarianceStore interface {
	Find(code string) (*ReconciliationVariance, bool)
	Save(item *ReconciliationVariance)
	Remove(code string) bool
	List() []*ReconciliationVariance
}

// MemoryReconciliationVarianceStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationVarianceStore struct {
	Items map[string]*ReconciliationVariance
	Order []string
}

var _ ReconciliationVarianceStore = (*MemoryReconciliationVarianceStore)(nil)

func (m *MemoryReconciliationVarianceStore) Find(code string) (*ReconciliationVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationVarianceStore) Save(item *ReconciliationVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationVarianceStore) Remove(code string) bool {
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

func (m *MemoryReconciliationVarianceStore) List() []*ReconciliationVariance {
	out := []*ReconciliationVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationVarianceStore() ReconciliationVarianceStore {
	return &MemoryReconciliationVarianceStore{Items: map[string]*ReconciliationVariance{}, Order: []string{}}
}

// CachedReconciliationVarianceStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationVarianceStore struct {
	Inner  ReconciliationVarianceStore
	Cache  *cache.TTLCache[*ReconciliationVariance]
	Hits   int
	Misses int
}

var _ ReconciliationVarianceStore = (*CachedReconciliationVarianceStore)(nil)

func (c *CachedReconciliationVarianceStore) Find(code string) (*ReconciliationVariance, bool) {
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

func (c *CachedReconciliationVarianceStore) Save(item *ReconciliationVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationVarianceStore) List() []*ReconciliationVariance {
	return c.Inner.List()
}

func NewCachedReconciliationVarianceStore(inner ReconciliationVarianceStore, ttl int, clockValue clock.Clock) ReconciliationVarianceStore {
	return &CachedReconciliationVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationVarianceQuery selects reconciliation variances. Empty fields match all.
type ReconciliationVarianceQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (r *ReconciliationVarianceQuery) Matches(item *ReconciliationVariance) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Version < r.MinVersion {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationVarianceQuery) Apply(items []*ReconciliationVariance) []*ReconciliationVariance {
	matched := collections.Filter(items, func(candidate *ReconciliationVariance) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationVariances(store ReconciliationVarianceStore, query *ReconciliationVarianceQuery) []*ReconciliationVariance {
	return query.Apply(store.List())
}

// ProbeReconciliationVariance runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationVariance() int {
	policy := retry.DefaultPolicy("reconciliation-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyReconciliationVariance names the band a reconciliation variance score falls in.
func ClassifyReconciliationVariance(score float64) string {
	if score < 2.1 {
		return "elevated"
	}
	if score < 27.2 {
		return "critical"
	}
	if score < 51.4 {
		return "low"
	}
	if score < 66.1 {
		return "watch"
	}
	return "minimal"
}
