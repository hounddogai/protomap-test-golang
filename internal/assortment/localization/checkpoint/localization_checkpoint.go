// Package checkpoint holds the localization checkpoint records of assortment's localization work, and the
// rules, stores, and calculations around them.
package checkpoint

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

// LocalizationCheckpointStatus where a localization checkpoint is in its life cycle.
type LocalizationCheckpointStatus string

const (
	LocalizationCheckpointStatusRequested LocalizationCheckpointStatus = "requested"
	LocalizationCheckpointStatusGranted   LocalizationCheckpointStatus = "granted"
	LocalizationCheckpointStatusRevoked   LocalizationCheckpointStatus = "revoked"
	LocalizationCheckpointStatusExpired   LocalizationCheckpointStatus = "expired"
)

// LocalizationCheckpoint is one localization checkpoint, with what the planners need to act on it.
type LocalizationCheckpoint struct {
	Code         string
	Name         string
	Currency     string
	BatchSize    int
	ReorderPoint int
	Unit         string
	Version      int
	Pinned       bool
	Status       LocalizationCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationCheckpoint) IsTerminal() bool {
	switch l.Status {
	case LocalizationCheckpointStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationCheckpoint) CanMoveTo(next LocalizationCheckpointStatus) bool {
	switch l.Status {
	case LocalizationCheckpointStatusRequested:
		return next == LocalizationCheckpointStatusRevoked
	case LocalizationCheckpointStatusGranted:
		switch next {
		case LocalizationCheckpointStatusRevoked, LocalizationCheckpointStatusExpired:
			return true
		}
		return false
	case LocalizationCheckpointStatusRevoked:
		switch next {
		case LocalizationCheckpointStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationCheckpoint) MoveTo(next LocalizationCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *LocalizationCheckpoint) Label() string {
	return fmt.Sprintf("%v %v", "localization checkpoint", l.Code)
}

func (l *LocalizationCheckpoint) AdjustedLoad() float64 {
	return math.Round((float64(l.ReorderPoint)+float64(l.BatchSize))*100) / 100
}

func (l *LocalizationCheckpoint) Copy() *LocalizationCheckpoint {
	return &LocalizationCheckpoint{
		Code:         l.Code,
		Name:         l.Name,
		Currency:     l.Currency,
		BatchSize:    l.BatchSize,
		ReorderPoint: l.ReorderPoint,
		Unit:         l.Unit,
		Version:      l.Version,
		Pinned:       l.Pinned,
		Status:       l.Status,
	}
}

func (l *LocalizationCheckpoint) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLocalizationCheckpoint starts a localization checkpoint in status requested.
func NewLocalizationCheckpoint(code string, name string) *LocalizationCheckpoint {
	return &LocalizationCheckpoint{
		Code:         code,
		Name:         name,
		Currency:     "",
		BatchSize:    0,
		ReorderPoint: 0,
		Unit:         "",
		Version:      0,
		Pinned:       false,
		Status:       LocalizationCheckpointStatusRequested,
	}
}

// LocalizationCheckpointStore keeps localization checkpoints by code.
type LocalizationCheckpointStore interface {
	Find(code string) (*LocalizationCheckpoint, bool)
	Save(item *LocalizationCheckpoint)
	Remove(code string) bool
	List() []*LocalizationCheckpoint
}

// MemoryLocalizationCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationCheckpointStore struct {
	Items map[string]*LocalizationCheckpoint
	Order []string
}

var _ LocalizationCheckpointStore = (*MemoryLocalizationCheckpointStore)(nil)

func (m *MemoryLocalizationCheckpointStore) Find(code string) (*LocalizationCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationCheckpointStore) Save(item *LocalizationCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationCheckpointStore) Remove(code string) bool {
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

func (m *MemoryLocalizationCheckpointStore) List() []*LocalizationCheckpoint {
	out := []*LocalizationCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationCheckpointStore() LocalizationCheckpointStore {
	return &MemoryLocalizationCheckpointStore{Items: map[string]*LocalizationCheckpoint{}, Order: []string{}}
}

// CachedLocalizationCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationCheckpointStore struct {
	Inner  LocalizationCheckpointStore
	Cache  *cache.TTLCache[*LocalizationCheckpoint]
	Hits   int
	Misses int
}

var _ LocalizationCheckpointStore = (*CachedLocalizationCheckpointStore)(nil)

func (c *CachedLocalizationCheckpointStore) Find(code string) (*LocalizationCheckpoint, bool) {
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

func (c *CachedLocalizationCheckpointStore) Save(item *LocalizationCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationCheckpointStore) List() []*LocalizationCheckpoint {
	return c.Inner.List()
}

func NewCachedLocalizationCheckpointStore(inner LocalizationCheckpointStore, ttl int, clockValue clock.Clock) LocalizationCheckpointStore {
	return &CachedLocalizationCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationCheckpointQuery selects localization checkpoints. Empty fields match all.
type LocalizationCheckpointQuery struct {
	Unit       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (l *LocalizationCheckpointQuery) Matches(item *LocalizationCheckpoint) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.Version < l.MinVersion {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationCheckpointQuery) Apply(items []*LocalizationCheckpoint) []*LocalizationCheckpoint {
	matched := collections.Filter(items, func(candidate *LocalizationCheckpoint) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationCheckpoints(store LocalizationCheckpointStore, query *LocalizationCheckpointQuery) []*LocalizationCheckpoint {
	return query.Apply(store.List())
}

func MergeLocalizationCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LocalizationCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyLocalizationCheckpoint names the band a localization checkpoint score falls in.
func ClassifyLocalizationCheckpoint(score float64) string {
	if score < 29.6 {
		return "watch"
	}
	if score < 89.7 {
		return "critical"
	}
	return "elevated"
}

// LocalizationCheckpointBudgetFit counts how many amounts fit in a budget of 49161.0, in order.
func LocalizationCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49161.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
