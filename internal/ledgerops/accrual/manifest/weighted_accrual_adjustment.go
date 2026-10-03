package manifest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedAccrualAdjustmentStatus where a weighted accrual adjustment is in its life cycle.
type WeightedAccrualAdjustmentStatus string

const (
	WeightedAccrualAdjustmentStatusPlanned    WeightedAccrualAdjustmentStatus = "planned"
	WeightedAccrualAdjustmentStatusScheduled  WeightedAccrualAdjustmentStatus = "scheduled"
	WeightedAccrualAdjustmentStatusInProgress WeightedAccrualAdjustmentStatus = "in_progress"
	WeightedAccrualAdjustmentStatusCompleted  WeightedAccrualAdjustmentStatus = "completed"
	WeightedAccrualAdjustmentStatusCancelled  WeightedAccrualAdjustmentStatus = "cancelled"
)

// WeightedAccrualAdjustment is a weighted accrual adjustment as the accrual team keeps it.
type WeightedAccrualAdjustment struct {
	Code     string
	Title    string
	Cost     float64
	Margin   float64
	Category string
	Status   WeightedAccrualAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedAccrualAdjustment) IsTerminal() bool {
	switch w.Status {
	case WeightedAccrualAdjustmentStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedAccrualAdjustment) CanMoveTo(next WeightedAccrualAdjustmentStatus) bool {
	switch w.Status {
	case WeightedAccrualAdjustmentStatusPlanned:
		switch next {
		case WeightedAccrualAdjustmentStatusInProgress, WeightedAccrualAdjustmentStatusCancelled:
			return true
		}
		return false
	case WeightedAccrualAdjustmentStatusScheduled:
		switch next {
		case WeightedAccrualAdjustmentStatusCompleted, WeightedAccrualAdjustmentStatusCancelled:
			return true
		}
		return false
	case WeightedAccrualAdjustmentStatusInProgress:
		switch next {
		case WeightedAccrualAdjustmentStatusCompleted, WeightedAccrualAdjustmentStatusCancelled:
			return true
		}
		return false
	case WeightedAccrualAdjustmentStatusCompleted:
		switch next {
		case WeightedAccrualAdjustmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedAccrualAdjustment) MoveTo(next WeightedAccrualAdjustmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted accrual adjustment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedAccrualAdjustment) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Title)
}

func (w *WeightedAccrualAdjustment) WeightedVolume() float64 {
	return math.Round((w.Margin+w.Cost)*100) / 100
}

func (w *WeightedAccrualAdjustment) Copy() *WeightedAccrualAdjustment {
	return &WeightedAccrualAdjustment{
		Code:     w.Code,
		Title:    w.Title,
		Cost:     w.Cost,
		Margin:   w.Margin,
		Category: w.Category,
		Status:   w.Status,
	}
}

func (w *WeightedAccrualAdjustment) GroupKey() string {
	return text.Normalize(w.Category)
}

// NewWeightedAccrualAdjustment starts a weighted accrual adjustment in status planned.
func NewWeightedAccrualAdjustment(code string, title string) *WeightedAccrualAdjustment {
	return &WeightedAccrualAdjustment{
		Code:     code,
		Title:    title,
		Cost:     0.0,
		Margin:   0.0,
		Category: "",
		Status:   WeightedAccrualAdjustmentStatusPlanned,
	}
}

// WeightedAccrualAdjustmentStore keeps weighted accrual adjustments by code.
type WeightedAccrualAdjustmentStore interface {
	Find(code string) (*WeightedAccrualAdjustment, bool)
	Save(item *WeightedAccrualAdjustment)
	Remove(code string) bool
	List() []*WeightedAccrualAdjustment
}

// MemoryWeightedAccrualAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryWeightedAccrualAdjustmentStore struct {
	Items map[string]*WeightedAccrualAdjustment
	Order []string
}

var _ WeightedAccrualAdjustmentStore = (*MemoryWeightedAccrualAdjustmentStore)(nil)

func (m *MemoryWeightedAccrualAdjustmentStore) Find(code string) (*WeightedAccrualAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedAccrualAdjustmentStore) Save(item *WeightedAccrualAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedAccrualAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryWeightedAccrualAdjustmentStore) List() []*WeightedAccrualAdjustment {
	out := []*WeightedAccrualAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedAccrualAdjustmentStore() WeightedAccrualAdjustmentStore {
	return &MemoryWeightedAccrualAdjustmentStore{
		Items: map[string]*WeightedAccrualAdjustment{},
		Order: []string{},
	}
}

// CachedWeightedAccrualAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedWeightedAccrualAdjustmentStore struct {
	Inner  WeightedAccrualAdjustmentStore
	Cache  *cache.TTLCache[*WeightedAccrualAdjustment]
	Hits   int
	Misses int
}

var _ WeightedAccrualAdjustmentStore = (*CachedWeightedAccrualAdjustmentStore)(nil)

func (c *CachedWeightedAccrualAdjustmentStore) Find(code string) (*WeightedAccrualAdjustment, bool) {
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

func (c *CachedWeightedAccrualAdjustmentStore) Save(item *WeightedAccrualAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedAccrualAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedAccrualAdjustmentStore) List() []*WeightedAccrualAdjustment {
	return c.Inner.List()
}

func NewCachedWeightedAccrualAdjustmentStore(inner WeightedAccrualAdjustmentStore, ttl int, clockValue clock.Clock) WeightedAccrualAdjustmentStore {
	return &CachedWeightedAccrualAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedAccrualAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedAccrualAdjustmentQuery selects weighted accrual adjustments. Empty fields match all.
type WeightedAccrualAdjustmentQuery struct {
	Category  string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (w *WeightedAccrualAdjustmentQuery) Matches(item *WeightedAccrualAdjustment) bool {
	if w.Category != "" && text.Normalize(item.Category) != text.Normalize(w.Category) {
		return false
	}
	if item.Margin < w.MinMargin {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedAccrualAdjustmentQuery) Apply(items []*WeightedAccrualAdjustment) []*WeightedAccrualAdjustment {
	matched := collections.Filter(items, func(candidate *WeightedAccrualAdjustment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedAccrualAdjustments(store WeightedAccrualAdjustmentStore, query *WeightedAccrualAdjustmentQuery) []*WeightedAccrualAdjustment {
	return query.Apply(store.List())
}

// ProbeWeightedAccrualAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeWeightedAccrualAdjustment() int {
	policy := retry.DefaultPolicy("weighted-accrual-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWeightedAccrualAdjustmentCode puts a weighted accrual adjustment code in its canonical WAA- form.
func NormalizeWeightedAccrualAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WAA-") {
		return clean
	}
	return fmt.Sprintf("WAA-%v", strings.ReplaceAll(clean, " ", "-"))
}
