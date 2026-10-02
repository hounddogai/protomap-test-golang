// Package cache holds an in-memory cache with a time to live and a capacity.
package cache

import (
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

// TTLCache ttlCache keeps up to capacity values for ttl seconds each, evicting the oldest first.
type TTLCache[V any] struct {
	Entries  map[string]V
	Expires  map[string]int
	Order    []string
	Capacity int
	TTL      int
	Clock    clock.Clock
}

func (tc *TTLCache[V]) Get(key string) (V, bool) {
	deadline, ok := tc.Expires[key]
	if !ok {
		return *new(V), false
	}
	if tc.Clock.Now() > deadline {
		delete(tc.Entries, key)
		delete(tc.Expires, key)
		return *new(V), false
	}
	value, ok := tc.Entries[key]
	if !ok {
		return *new(V), false
	}
	return value, true
}

func (tc *TTLCache[V]) Put(key string, value V) {
	if _, ok := tc.Entries[key]; !ok {
		tc.Order = append(tc.Order, key)
	}
	tc.Entries[key] = value
	tc.Expires[key] = tc.Clock.Now() + tc.TTL
	for len(tc.Order) > tc.Capacity && len(tc.Order) > 0 {
		oldest := tc.Order[0]
		tc.Order = tc.Order[1:]
		delete(tc.Entries, oldest)
		delete(tc.Expires, oldest)
	}
}

func (tc *TTLCache[V]) Size() int {
	return len(tc.Entries)
}

func (tc *TTLCache[V]) PurgeExpired() int {
	now := tc.Clock.Now()
	kept := []string{}
	removed := 0
	for _, key := range tc.Order {
		deadline := tc.Expires[key]
		if now > deadline {
			delete(tc.Entries, key)
			delete(tc.Expires, key)
			removed += 1
			continue
		}
		kept = append(kept, key)
	}
	tc.Order = kept
	return removed
}

func NewTTLCache[V any](capacity int, ttl int, clockValue clock.Clock) *TTLCache[V] {
	return &TTLCache[V]{
		Entries:  map[string]V{},
		Expires:  map[string]int{},
		Order:    []string{},
		Capacity: capacity,
		TTL:      ttl,
		Clock:    clockValue,
	}
}
