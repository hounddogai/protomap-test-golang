// Package reservation holds the onboarding reservation records of vendorhub's onboarding work, and the rules,
// stores, and calculations around them.
package reservation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingReservationStatus where a onboarding reservation is in its life cycle.
type OnboardingReservationStatus string

const (
	OnboardingReservationStatusProposed  OnboardingReservationStatus = "proposed"
	OnboardingReservationStatusApproved  OnboardingReservationStatus = "approved"
	OnboardingReservationStatusRejected  OnboardingReservationStatus = "rejected"
	OnboardingReservationStatusWithdrawn OnboardingReservationStatus = "withdrawn"
)

// OnboardingReservation is one onboarding reservation, with what the planners need to act on it.
type OnboardingReservation struct {
	Code         string
	Name         string
	Weight       float64
	DiscountRate float64
	Ratio        float64
	Status       OnboardingReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingReservation) IsTerminal() bool {
	switch o.Status {
	case OnboardingReservationStatusWithdrawn:
		return true
	}
	return false
}

func (o *OnboardingReservation) CanMoveTo(next OnboardingReservationStatus) bool {
	switch o.Status {
	case OnboardingReservationStatusProposed:
		return next == OnboardingReservationStatusApproved || next == OnboardingReservationStatusWithdrawn
	case OnboardingReservationStatusApproved:
		switch next {
		case OnboardingReservationStatusRejected, OnboardingReservationStatusWithdrawn:
			return true
		}
		return false
	case OnboardingReservationStatusRejected:
		return next == OnboardingReservationStatusWithdrawn
	}
	return false
}

func (o *OnboardingReservation) MoveTo(next OnboardingReservationStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding reservation %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingReservation) Label() string {
	return fmt.Sprintf("%v %v", "onboarding reservation", o.Code)
}

func (o *OnboardingReservation) ProjectedLoad() float64 {
	return math.Round((o.Ratio+o.Weight)*100) / 100
}

func (o *OnboardingReservation) Copy() *OnboardingReservation {
	return &OnboardingReservation{
		Code:         o.Code,
		Name:         o.Name,
		Weight:       o.Weight,
		DiscountRate: o.DiscountRate,
		Ratio:        o.Ratio,
		Status:       o.Status,
	}
}

func (o *OnboardingReservation) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOnboardingReservation starts a onboarding reservation in status proposed.
func NewOnboardingReservation(code string, name string) *OnboardingReservation {
	return &OnboardingReservation{
		Code:         code,
		Name:         name,
		Weight:       0.0,
		DiscountRate: 0.0,
		Ratio:        0.0,
		Status:       OnboardingReservationStatusProposed,
	}
}

// OnboardingReservationStore keeps onboarding reservations by code.
type OnboardingReservationStore interface {
	Find(code string) (*OnboardingReservation, bool)
	Save(item *OnboardingReservation)
	Remove(code string) bool
	List() []*OnboardingReservation
}

// MemoryOnboardingReservationStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingReservationStore struct {
	Items map[string]*OnboardingReservation
	Order []string
}

var _ OnboardingReservationStore = (*MemoryOnboardingReservationStore)(nil)

func (m *MemoryOnboardingReservationStore) Find(code string) (*OnboardingReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingReservationStore) Save(item *OnboardingReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingReservationStore) Remove(code string) bool {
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

func (m *MemoryOnboardingReservationStore) List() []*OnboardingReservation {
	out := []*OnboardingReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingReservationStore() OnboardingReservationStore {
	return &MemoryOnboardingReservationStore{Items: map[string]*OnboardingReservation{}, Order: []string{}}
}

// CachedOnboardingReservationStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingReservationStore struct {
	Inner  OnboardingReservationStore
	Cache  *cache.TTLCache[*OnboardingReservation]
	Hits   int
	Misses int
}

var _ OnboardingReservationStore = (*CachedOnboardingReservationStore)(nil)

func (c *CachedOnboardingReservationStore) Find(code string) (*OnboardingReservation, bool) {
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

func (c *CachedOnboardingReservationStore) Save(item *OnboardingReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingReservationStore) List() []*OnboardingReservation {
	return c.Inner.List()
}

func NewCachedOnboardingReservationStore(inner OnboardingReservationStore, ttl int, clockValue clock.Clock) OnboardingReservationStore {
	return &CachedOnboardingReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingReservationQuery selects onboarding reservations. Empty fields match all.
type OnboardingReservationQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (o *OnboardingReservationQuery) Matches(item *OnboardingReservation) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.DiscountRate < o.MinDiscountRate {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingReservationQuery) Apply(items []*OnboardingReservation) []*OnboardingReservation {
	matched := collections.Filter(items, func(candidate *OnboardingReservation) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingReservations(store OnboardingReservationStore, query *OnboardingReservationQuery) []*OnboardingReservation {
	return query.Apply(store.List())
}

// NormalizeOnboardingReservationCode puts a onboarding reservation code in its canonical OR- form.
func NormalizeOnboardingReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OR-") {
		return clean
	}
	return fmt.Sprintf("OR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OnboardingReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
