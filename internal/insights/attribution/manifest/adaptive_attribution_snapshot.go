package manifest

import (
	"fmt"
	"math"
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveAttributionSnapshotStatus where a adaptive attribution snapshot is in its life cycle.
type AdaptiveAttributionSnapshotStatus string

const (
	AdaptiveAttributionSnapshotStatusPlanned    AdaptiveAttributionSnapshotStatus = "planned"
	AdaptiveAttributionSnapshotStatusScheduled  AdaptiveAttributionSnapshotStatus = "scheduled"
	AdaptiveAttributionSnapshotStatusInProgress AdaptiveAttributionSnapshotStatus = "in_progress"
	AdaptiveAttributionSnapshotStatusCompleted  AdaptiveAttributionSnapshotStatus = "completed"
	AdaptiveAttributionSnapshotStatusCancelled  AdaptiveAttributionSnapshotStatus = "cancelled"
)

// AdaptiveAttributionSnapshot is a adaptive attribution snapshot. Its code is unique within a tenant.
type AdaptiveAttributionSnapshot struct {
	Code      string
	Label     string
	Locale    string
	Aisle     string
	Ratio     float64
	GraceDays int
	ShelfCode string
	Phone     string
	PromoCode string
	Status    AdaptiveAttributionSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAttributionSnapshot) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAttributionSnapshotStatusCancelled:
		return true
	}
	return false
}

func (a *AdaptiveAttributionSnapshot) CanMoveTo(next AdaptiveAttributionSnapshotStatus) bool {
	switch a.Status {
	case AdaptiveAttributionSnapshotStatusPlanned:
		return next == AdaptiveAttributionSnapshotStatusInProgress || next == AdaptiveAttributionSnapshotStatusCancelled
	case AdaptiveAttributionSnapshotStatusScheduled:
		switch next {
		case AdaptiveAttributionSnapshotStatusInProgress, AdaptiveAttributionSnapshotStatusCancelled:
			return true
		}
		return false
	case AdaptiveAttributionSnapshotStatusInProgress:
		switch next {
		case AdaptiveAttributionSnapshotStatusCancelled:
			return true
		}
		return false
	case AdaptiveAttributionSnapshotStatusCompleted:
		return next == AdaptiveAttributionSnapshotStatusCancelled
	}
	return false
}

func (a *AdaptiveAttributionSnapshot) MoveTo(next AdaptiveAttributionSnapshotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive attribution snapshot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveAttributionSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AdaptiveAttributionSnapshot) EffectiveTotal() float64 {
	return math.Round((float64(a.GraceDays)+a.Ratio)*100) / 100
}

func (a *AdaptiveAttributionSnapshot) Copy() *AdaptiveAttributionSnapshot {
	return &AdaptiveAttributionSnapshot{
		Code:      a.Code,
		Label:     a.Label,
		Locale:    a.Locale,
		Aisle:     a.Aisle,
		Ratio:     a.Ratio,
		GraceDays: a.GraceDays,
		ShelfCode: a.ShelfCode,
		Phone:     a.Phone,
		PromoCode: a.PromoCode,
		Status:    a.Status,
	}
}

func (a *AdaptiveAttributionSnapshot) GroupKey() string {
	return text.Normalize(a.Locale)
}

// NewAdaptiveAttributionSnapshot starts a adaptive attribution snapshot in status planned.
func NewAdaptiveAttributionSnapshot(code string, label string) *AdaptiveAttributionSnapshot {
	return &AdaptiveAttributionSnapshot{
		Code:      code,
		Label:     label,
		Locale:    "",
		Aisle:     "",
		Ratio:     0.0,
		GraceDays: 0,
		ShelfCode: "",
		Phone:     "",
		PromoCode: "",
		Status:    AdaptiveAttributionSnapshotStatusPlanned,
	}
}

// AdaptiveAttributionSnapshotStore keeps adaptive attribution snapshots by code.
type AdaptiveAttributionSnapshotStore interface {
	Find(code string) (*AdaptiveAttributionSnapshot, bool)
	Save(item *AdaptiveAttributionSnapshot)
	Remove(code string) bool
	List() []*AdaptiveAttributionSnapshot
}

// MemoryAdaptiveAttributionSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveAttributionSnapshotStore struct {
	Items map[string]*AdaptiveAttributionSnapshot
	Order []string
}

var _ AdaptiveAttributionSnapshotStore = (*MemoryAdaptiveAttributionSnapshotStore)(nil)

func (m *MemoryAdaptiveAttributionSnapshotStore) Find(code string) (*AdaptiveAttributionSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveAttributionSnapshotStore) Save(item *AdaptiveAttributionSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveAttributionSnapshotStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveAttributionSnapshotStore) List() []*AdaptiveAttributionSnapshot {
	out := []*AdaptiveAttributionSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveAttributionSnapshotStore() AdaptiveAttributionSnapshotStore {
	return &MemoryAdaptiveAttributionSnapshotStore{
		Items: map[string]*AdaptiveAttributionSnapshot{},
		Order: []string{},
	}
}

// CachedAdaptiveAttributionSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveAttributionSnapshotStore struct {
	Inner  AdaptiveAttributionSnapshotStore
	Cache  *cache.TTLCache[*AdaptiveAttributionSnapshot]
	Hits   int
	Misses int
}

var _ AdaptiveAttributionSnapshotStore = (*CachedAdaptiveAttributionSnapshotStore)(nil)

func (c *CachedAdaptiveAttributionSnapshotStore) Find(code string) (*AdaptiveAttributionSnapshot, bool) {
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

func (c *CachedAdaptiveAttributionSnapshotStore) Save(item *AdaptiveAttributionSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveAttributionSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveAttributionSnapshotStore) List() []*AdaptiveAttributionSnapshot {
	return c.Inner.List()
}

func NewCachedAdaptiveAttributionSnapshotStore(inner AdaptiveAttributionSnapshotStore, ttl int, clockValue clock.Clock) AdaptiveAttributionSnapshotStore {
	return &CachedAdaptiveAttributionSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveAttributionSnapshot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveAttributionSnapshotQuery selects adaptive attribution snapshots. Empty fields match all.
type AdaptiveAttributionSnapshotQuery struct {
	Locale       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (a *AdaptiveAttributionSnapshotQuery) Matches(item *AdaptiveAttributionSnapshot) bool {
	if a.Locale != "" && text.Normalize(item.Locale) != text.Normalize(a.Locale) {
		return false
	}
	if item.GraceDays < a.MinGraceDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveAttributionSnapshotQuery) Apply(items []*AdaptiveAttributionSnapshot) []*AdaptiveAttributionSnapshot {
	matched := collections.Filter(items, func(candidate *AdaptiveAttributionSnapshot) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveAttributionSnapshots(store AdaptiveAttributionSnapshotStore, query *AdaptiveAttributionSnapshotQuery) []*AdaptiveAttributionSnapshot {
	return query.Apply(store.List())
}

// ClassifyAdaptiveAttributionSnapshot names the band a adaptive attribution snapshot score falls in.
func ClassifyAdaptiveAttributionSnapshot(score float64) string {
	if score < 44.4 {
		return "medium"
	}
	if score < 93.3 {
		return "minimal"
	}
	return "high"
}

func AdaptiveAttributionSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
