package exception

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionScheduleStatus where a commission schedule is in its life cycle.
type CommissionScheduleStatus string

const (
	CommissionScheduleStatusPlanned    CommissionScheduleStatus = "planned"
	CommissionScheduleStatusScheduled  CommissionScheduleStatus = "scheduled"
	CommissionScheduleStatusInProgress CommissionScheduleStatus = "in_progress"
	CommissionScheduleStatusCompleted  CommissionScheduleStatus = "completed"
	CommissionScheduleStatusCancelled  CommissionScheduleStatus = "cancelled"
)

// CommissionSchedule is one commission schedule, with what the planners need to act on it.
type CommissionSchedule struct {
	Code            string
	Name            string
	DurationMinutes int
	BasketSize      int
	BatchSize       int
	Locale          string
	UpdatedAt       int
	ListPrice       float64
	Cost            float64
	Unit            string
	Threshold       float64
	Status          CommissionScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionSchedule) IsTerminal() bool {
	switch c.Status {
	case CommissionScheduleStatusCancelled:
		return true
	}
	return false
}

func (c *CommissionSchedule) CanMoveTo(next CommissionScheduleStatus) bool {
	switch c.Status {
	case CommissionScheduleStatusPlanned:
		switch next {
		case CommissionScheduleStatusScheduled, CommissionScheduleStatusCompleted:
			return true
		}
		return false
	case CommissionScheduleStatusScheduled:
		switch next {
		case CommissionScheduleStatusCompleted:
			return true
		}
		return false
	case CommissionScheduleStatusInProgress:
		return next == CommissionScheduleStatusCancelled
	case CommissionScheduleStatusCompleted:
		switch next {
		case CommissionScheduleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionSchedule) MoveTo(next CommissionScheduleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission schedule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionSchedule) Label() string {
	return fmt.Sprintf("%v %v", "commission schedule", c.Code)
}

func (c *CommissionSchedule) ProjectedLoad() float64 {
	return math.Round((c.ListPrice-c.Threshold)*100) / 100
}

func (c *CommissionSchedule) Copy() *CommissionSchedule {
	return &CommissionSchedule{
		Code:            c.Code,
		Name:            c.Name,
		DurationMinutes: c.DurationMinutes,
		BasketSize:      c.BasketSize,
		BatchSize:       c.BatchSize,
		Locale:          c.Locale,
		UpdatedAt:       c.UpdatedAt,
		ListPrice:       c.ListPrice,
		Cost:            c.Cost,
		Unit:            c.Unit,
		Threshold:       c.Threshold,
		Status:          c.Status,
	}
}

func (c *CommissionSchedule) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCommissionSchedule starts a commission schedule in status planned.
func NewCommissionSchedule(code string, name string) *CommissionSchedule {
	return &CommissionSchedule{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		BasketSize:      0,
		BatchSize:       0,
		Locale:          "",
		UpdatedAt:       0,
		ListPrice:       0.0,
		Cost:            0.0,
		Unit:            "",
		Threshold:       0.0,
		Status:          CommissionScheduleStatusPlanned,
	}
}

// CommissionScheduleStore keeps commission schedules by code.
type CommissionScheduleStore interface {
	Find(code string) (*CommissionSchedule, bool)
	Save(item *CommissionSchedule)
	Remove(code string) bool
	List() []*CommissionSchedule
}

// MemoryCommissionScheduleStore keeps records in memory, in the order they were first saved.
type MemoryCommissionScheduleStore struct {
	Items map[string]*CommissionSchedule
	Order []string
}

var _ CommissionScheduleStore = (*MemoryCommissionScheduleStore)(nil)

func (m *MemoryCommissionScheduleStore) Find(code string) (*CommissionSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionScheduleStore) Save(item *CommissionSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionScheduleStore) Remove(code string) bool {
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

func (m *MemoryCommissionScheduleStore) List() []*CommissionSchedule {
	out := []*CommissionSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionScheduleStore() CommissionScheduleStore {
	return &MemoryCommissionScheduleStore{Items: map[string]*CommissionSchedule{}, Order: []string{}}
}

// CachedCommissionScheduleStore serves reads from a short-lived cache in front of another store.
type CachedCommissionScheduleStore struct {
	Inner  CommissionScheduleStore
	Cache  *cache.TTLCache[*CommissionSchedule]
	Hits   int
	Misses int
}

var _ CommissionScheduleStore = (*CachedCommissionScheduleStore)(nil)

func (c *CachedCommissionScheduleStore) Find(code string) (*CommissionSchedule, bool) {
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

func (c *CachedCommissionScheduleStore) Save(item *CommissionSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionScheduleStore) List() []*CommissionSchedule {
	return c.Inner.List()
}

func NewCachedCommissionScheduleStore(inner CommissionScheduleStore, ttl int, clockValue clock.Clock) CommissionScheduleStore {
	return &CachedCommissionScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionSchedule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionScheduleQuery selects commission schedules. Empty fields match all.
type CommissionScheduleQuery struct {
	Locale       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (c *CommissionScheduleQuery) Matches(item *CommissionSchedule) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.ListPrice < c.MinListPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionScheduleQuery) Apply(items []*CommissionSchedule) []*CommissionSchedule {
	matched := collections.Filter(items, func(candidate *CommissionSchedule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionSchedules(store CommissionScheduleStore, query *CommissionScheduleQuery) []*CommissionSchedule {
	return query.Apply(store.List())
}

func CommissionScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func CommissionScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
