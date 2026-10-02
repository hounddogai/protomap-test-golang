package proposal

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedCommissionClaimStatus where a weighted commission claim is in its life cycle.
type WeightedCommissionClaimStatus string

const (
	WeightedCommissionClaimStatusPlanned    WeightedCommissionClaimStatus = "planned"
	WeightedCommissionClaimStatusScheduled  WeightedCommissionClaimStatus = "scheduled"
	WeightedCommissionClaimStatusInProgress WeightedCommissionClaimStatus = "in_progress"
	WeightedCommissionClaimStatusCompleted  WeightedCommissionClaimStatus = "completed"
	WeightedCommissionClaimStatusCancelled  WeightedCommissionClaimStatus = "cancelled"
)

// WeightedCommissionClaim is a weighted commission claim as the commission team keeps it.
type WeightedCommissionClaim struct {
	Code      string
	Title     string
	ExpiresAt int
	Rate      float64
	BatchSize int
	Status    WeightedCommissionClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedCommissionClaim) IsTerminal() bool {
	switch w.Status {
	case WeightedCommissionClaimStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedCommissionClaim) CanMoveTo(next WeightedCommissionClaimStatus) bool {
	switch w.Status {
	case WeightedCommissionClaimStatusPlanned:
		switch next {
		case WeightedCommissionClaimStatusCompleted, WeightedCommissionClaimStatusCancelled:
			return true
		}
		return false
	case WeightedCommissionClaimStatusScheduled:
		return next == WeightedCommissionClaimStatusCompleted || next == WeightedCommissionClaimStatusCancelled
	case WeightedCommissionClaimStatusInProgress:
		return next == WeightedCommissionClaimStatusCompleted
	case WeightedCommissionClaimStatusCompleted:
		switch next {
		case WeightedCommissionClaimStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedCommissionClaim) MoveTo(next WeightedCommissionClaimStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted commission claim %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedCommissionClaim) Label() string {
	return fmt.Sprintf("%v %v", "weighted commission claim", w.Code)
}

func (w *WeightedCommissionClaim) EffectiveLoad() float64 {
	return math.Round(float64(w.ExpiresAt)*float64(w.BatchSize)*100) / 100
}

func (w *WeightedCommissionClaim) Copy() *WeightedCommissionClaim {
	return &WeightedCommissionClaim{
		Code:      w.Code,
		Title:     w.Title,
		ExpiresAt: w.ExpiresAt,
		Rate:      w.Rate,
		BatchSize: w.BatchSize,
		Status:    w.Status,
	}
}

func (w *WeightedCommissionClaim) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedCommissionClaim starts a weighted commission claim in status planned.
func NewWeightedCommissionClaim(code string, title string) *WeightedCommissionClaim {
	return &WeightedCommissionClaim{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Rate:      0.0,
		BatchSize: 0,
		Status:    WeightedCommissionClaimStatusPlanned,
	}
}

// WeightedCommissionClaimStore keeps weighted commission claims by code.
type WeightedCommissionClaimStore interface {
	Find(code string) (*WeightedCommissionClaim, bool)
	Save(item *WeightedCommissionClaim)
	Remove(code string) bool
	List() []*WeightedCommissionClaim
}

// MemoryWeightedCommissionClaimStore keeps records in memory, in the order they were first saved.
type MemoryWeightedCommissionClaimStore struct {
	Items map[string]*WeightedCommissionClaim
	Order []string
}

var _ WeightedCommissionClaimStore = (*MemoryWeightedCommissionClaimStore)(nil)

func (m *MemoryWeightedCommissionClaimStore) Find(code string) (*WeightedCommissionClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedCommissionClaimStore) Save(item *WeightedCommissionClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedCommissionClaimStore) Remove(code string) bool {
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

func (m *MemoryWeightedCommissionClaimStore) List() []*WeightedCommissionClaim {
	out := []*WeightedCommissionClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedCommissionClaimStore() WeightedCommissionClaimStore {
	return &MemoryWeightedCommissionClaimStore{Items: map[string]*WeightedCommissionClaim{}, Order: []string{}}
}

// CachedWeightedCommissionClaimStore serves reads from a short-lived cache in front of another store.
type CachedWeightedCommissionClaimStore struct {
	Inner  WeightedCommissionClaimStore
	Cache  *cache.TTLCache[*WeightedCommissionClaim]
	Hits   int
	Misses int
}

var _ WeightedCommissionClaimStore = (*CachedWeightedCommissionClaimStore)(nil)

func (c *CachedWeightedCommissionClaimStore) Find(code string) (*WeightedCommissionClaim, bool) {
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

func (c *CachedWeightedCommissionClaimStore) Save(item *WeightedCommissionClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedCommissionClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedCommissionClaimStore) List() []*WeightedCommissionClaim {
	return c.Inner.List()
}

func NewCachedWeightedCommissionClaimStore(inner WeightedCommissionClaimStore, ttl int, clockValue clock.Clock) WeightedCommissionClaimStore {
	return &CachedWeightedCommissionClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedCommissionClaim](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedCommissionClaimQuery selects weighted commission claims. Empty fields match all.
type WeightedCommissionClaimQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (w *WeightedCommissionClaimQuery) Matches(item *WeightedCommissionClaim) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.BatchSize < w.MinBatchSize {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedCommissionClaimQuery) Apply(items []*WeightedCommissionClaim) []*WeightedCommissionClaim {
	matched := collections.Filter(items, func(candidate *WeightedCommissionClaim) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedCommissionClaims(store WeightedCommissionClaimStore, query *WeightedCommissionClaimQuery) []*WeightedCommissionClaim {
	return query.Apply(store.List())
}

// NormalizeWeightedCommissionClaimCode puts a weighted commission claim code in its canonical WCC- form.
func NormalizeWeightedCommissionClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WCC-") {
		return clean
	}
	return fmt.Sprintf("WCC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// WeightedCommissionClaimBudgetFit counts how many amounts fit in a budget of 96754.0, in order.
func WeightedCommissionClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 96754.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
