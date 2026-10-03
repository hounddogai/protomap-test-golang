// Package variance holds the curbside variance records of omnichannel's curbside work, and the rules, stores,
// and calculations around them.
package variance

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

// CurbsideVarianceStatus where a curbside variance is in its life cycle.
type CurbsideVarianceStatus string

const (
	CurbsideVarianceStatusProposed  CurbsideVarianceStatus = "proposed"
	CurbsideVarianceStatusApproved  CurbsideVarianceStatus = "approved"
	CurbsideVarianceStatusRejected  CurbsideVarianceStatus = "rejected"
	CurbsideVarianceStatusWithdrawn CurbsideVarianceStatus = "withdrawn"
)

// CurbsideVariance is one curbside variance, with what the planners need to act on it.
type CurbsideVariance struct {
	Code        string
	Label       string
	StoreID     string
	ExpiresAt   int
	Checksum    string
	Summary     string
	Minimum     float64
	ExternalRef string
	BasketSize  int
	Category    string
	Quantity    int
	Status      CurbsideVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideVariance) IsTerminal() bool {
	switch c.Status {
	case CurbsideVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (c *CurbsideVariance) CanMoveTo(next CurbsideVarianceStatus) bool {
	switch c.Status {
	case CurbsideVarianceStatusProposed:
		switch next {
		case CurbsideVarianceStatusWithdrawn:
			return true
		}
		return false
	case CurbsideVarianceStatusApproved:
		return next == CurbsideVarianceStatusRejected || next == CurbsideVarianceStatusWithdrawn
	case CurbsideVarianceStatusRejected:
		switch next {
		case CurbsideVarianceStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideVariance) MoveTo(next CurbsideVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideVariance) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CurbsideVariance) AdjustedTotal() float64 {
	return math.Round(float64(c.BasketSize)*float64(c.Quantity)*100) / 100
}

func (c *CurbsideVariance) Copy() *CurbsideVariance {
	return &CurbsideVariance{
		Code:        c.Code,
		Label:       c.Label,
		StoreID:     c.StoreID,
		ExpiresAt:   c.ExpiresAt,
		Checksum:    c.Checksum,
		Summary:     c.Summary,
		Minimum:     c.Minimum,
		ExternalRef: c.ExternalRef,
		BasketSize:  c.BasketSize,
		Category:    c.Category,
		Quantity:    c.Quantity,
		Status:      c.Status,
	}
}

func (c *CurbsideVariance) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCurbsideVariance starts a curbside variance in status proposed.
func NewCurbsideVariance(code string, label string) *CurbsideVariance {
	return &CurbsideVariance{
		Code:        code,
		Label:       label,
		StoreID:     "",
		ExpiresAt:   0,
		Checksum:    "",
		Summary:     "",
		Minimum:     0.0,
		ExternalRef: "",
		BasketSize:  0,
		Category:    "",
		Quantity:    0,
		Status:      CurbsideVarianceStatusProposed,
	}
}

// CurbsideVarianceStore keeps curbside variances by code.
type CurbsideVarianceStore interface {
	Find(code string) (*CurbsideVariance, bool)
	Save(item *CurbsideVariance)
	Remove(code string) bool
	List() []*CurbsideVariance
}

// MemoryCurbsideVarianceStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideVarianceStore struct {
	Items map[string]*CurbsideVariance
	Order []string
}

var _ CurbsideVarianceStore = (*MemoryCurbsideVarianceStore)(nil)

func (m *MemoryCurbsideVarianceStore) Find(code string) (*CurbsideVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideVarianceStore) Save(item *CurbsideVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideVarianceStore) Remove(code string) bool {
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

func (m *MemoryCurbsideVarianceStore) List() []*CurbsideVariance {
	out := []*CurbsideVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideVarianceStore() CurbsideVarianceStore {
	return &MemoryCurbsideVarianceStore{Items: map[string]*CurbsideVariance{}, Order: []string{}}
}

// CachedCurbsideVarianceStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideVarianceStore struct {
	Inner  CurbsideVarianceStore
	Cache  *cache.TTLCache[*CurbsideVariance]
	Hits   int
	Misses int
}

var _ CurbsideVarianceStore = (*CachedCurbsideVarianceStore)(nil)

func (c *CachedCurbsideVarianceStore) Find(code string) (*CurbsideVariance, bool) {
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

func (c *CachedCurbsideVarianceStore) Save(item *CurbsideVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideVarianceStore) List() []*CurbsideVariance {
	return c.Inner.List()
}

func NewCachedCurbsideVarianceStore(inner CurbsideVarianceStore, ttl int, clockValue clock.Clock) CurbsideVarianceStore {
	return &CachedCurbsideVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideVarianceQuery selects curbside variances. Empty fields match all.
type CurbsideVarianceQuery struct {
	Category      string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *CurbsideVarianceQuery) Matches(item *CurbsideVariance) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideVarianceQuery) Apply(items []*CurbsideVariance) []*CurbsideVariance {
	matched := collections.Filter(items, func(candidate *CurbsideVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideVariances(store CurbsideVarianceStore, query *CurbsideVarianceQuery) []*CurbsideVariance {
	return query.Apply(store.List())
}

// ProbeCurbsideVariance runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideVariance() int {
	policy := retry.DefaultPolicy("curbside-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CurbsideVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CurbsideVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
