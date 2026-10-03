package cache

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestEvictsTheOldestEntry(t *testing.T) {
	cacheValue := NewTTLCache[string](2, 60, &clock.FixedClock{At: 1000})
	cacheValue.Put("a", "1")
	cacheValue.Put("b", "2")
	cacheValue.Put("c", "3")
	if got, want := cacheValue.Size(), 2; got != want {
		t.Errorf("size: got %v, want %v", got, want)
	}
}

func TestForgetsExpiredEntries(t *testing.T) {
	clockValue := &clock.StepClock{Current: 0, Step: 100}
	cacheValue := NewTTLCache[string](8, 150, clockValue)
	cacheValue.Put("key", "value")
	if got, want := cacheValue.PurgeExpired(), 0; got != want {
		t.Errorf("purged early: got %v, want %v", got, want)
	}
	if got, want := cacheValue.PurgeExpired(), 1; got != want {
		t.Errorf("purged late: got %v, want %v", got, want)
	}
}
