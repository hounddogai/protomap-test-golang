package snapshot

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

// FeePreferenceStatus where a fee preference is in its life cycle.
type FeePreferenceStatus string

const (
	FeePreferenceStatusCreated   FeePreferenceStatus = "created"
	FeePreferenceStatusValidated FeePreferenceStatus = "validated"
	FeePreferenceStatusPublished FeePreferenceStatus = "published"
	FeePreferenceStatusRetired   FeePreferenceStatus = "retired"
)

// FeePreference is a fee preference. Its code is unique within a tenant.
type FeePreference struct {
	Code      string
	Title     string
	Attempts  int
	Version   int
	ListPrice float64
	Approved  bool
	Status    FeePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeePreference) IsTerminal() bool {
	switch f.Status {
	case FeePreferenceStatusRetired:
		return true
	}
	return false
}

func (f *FeePreference) CanMoveTo(next FeePreferenceStatus) bool {
	switch f.Status {
	case FeePreferenceStatusCreated:
		switch next {
		case FeePreferenceStatusPublished:
			return true
		}
		return false
	case FeePreferenceStatusValidated:
		return next == FeePreferenceStatusPublished || next == FeePreferenceStatusRetired
	case FeePreferenceStatusPublished:
		switch next {
		case FeePreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FeePreference) MoveTo(next FeePreferenceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee preference %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FeePreference) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FeePreference) NetExposure() float64 {
	return math.Round(float64(f.Attempts)*f.ListPrice*100) / 100
}

func (f *FeePreference) Copy() *FeePreference {
	return &FeePreference{
		Code:      f.Code,
		Title:     f.Title,
		Attempts:  f.Attempts,
		Version:   f.Version,
		ListPrice: f.ListPrice,
		Approved:  f.Approved,
		Status:    f.Status,
	}
}

func (f *FeePreference) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFeePreference starts a fee preference in status created.
func NewFeePreference(code string, title string) *FeePreference {
	return &FeePreference{
		Code:      code,
		Title:     title,
		Attempts:  0,
		Version:   0,
		ListPrice: 0.0,
		Approved:  false,
		Status:    FeePreferenceStatusCreated,
	}
}

// FeePreferenceStore keeps fee preferences by code.
type FeePreferenceStore interface {
	Find(code string) (*FeePreference, bool)
	Save(item *FeePreference)
	Remove(code string) bool
	List() []*FeePreference
}

// MemoryFeePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryFeePreferenceStore struct {
	Items map[string]*FeePreference
	Order []string
}

var _ FeePreferenceStore = (*MemoryFeePreferenceStore)(nil)

func (m *MemoryFeePreferenceStore) Find(code string) (*FeePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeePreferenceStore) Save(item *FeePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeePreferenceStore) Remove(code string) bool {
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

func (m *MemoryFeePreferenceStore) List() []*FeePreference {
	out := []*FeePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeePreferenceStore() FeePreferenceStore {
	return &MemoryFeePreferenceStore{Items: map[string]*FeePreference{}, Order: []string{}}
}

// CachedFeePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedFeePreferenceStore struct {
	Inner  FeePreferenceStore
	Cache  *cache.TTLCache[*FeePreference]
	Hits   int
	Misses int
}

var _ FeePreferenceStore = (*CachedFeePreferenceStore)(nil)

func (c *CachedFeePreferenceStore) Find(code string) (*FeePreference, bool) {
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

func (c *CachedFeePreferenceStore) Save(item *FeePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeePreferenceStore) List() []*FeePreference {
	return c.Inner.List()
}

func NewCachedFeePreferenceStore(inner FeePreferenceStore, ttl int, clockValue clock.Clock) FeePreferenceStore {
	return &CachedFeePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeePreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeePreferenceQuery selects fee preferences. Empty fields match all.
type FeePreferenceQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (f *FeePreferenceQuery) Matches(item *FeePreference) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Attempts < f.MinAttempts {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeePreferenceQuery) Apply(items []*FeePreference) []*FeePreference {
	matched := collections.Filter(items, func(candidate *FeePreference) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeePreferences(store FeePreferenceStore, query *FeePreferenceQuery) []*FeePreference {
	return query.Apply(store.List())
}

func MergeFeePreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FeePreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
