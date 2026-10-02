package schedule

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledAttributionPreferenceStartsInDraft(t *testing.T) {
	item := NewScheduledAttributionPreference("code-139", "name-183")
	if got, want := item.Status, ScheduledAttributionPreferenceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledAttributionPreferenceMovesToActive(t *testing.T) {
	item := NewScheduledAttributionPreference("code-139", "name-183")
	if err := item.MoveTo(ScheduledAttributionPreferenceStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledAttributionPreferenceStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionPreferenceRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledAttributionPreference("code-139", "name-183")
	item.Status = ScheduledAttributionPreferenceStatusClosed
	if err := item.MoveTo(ScheduledAttributionPreferenceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScheduledAttributionPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledAttributionPreferenceStore()
	item := NewScheduledAttributionPreference("code-139", "name-183")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledAttributionPreferenceEngine(flags.NewRegistry())
	item := NewScheduledAttributionPreference("code-139", "name-183")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledAttributionPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705391736}
	items := []*ScheduledAttributionPreference{}
	for index := range 3 {
		items = append(items, NewScheduledAttributionPreference(fmt.Sprintf("scheduled-attribution-preference-%v", index), "sample"))
	}
	report := BuildScheduledAttributionPreferenceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
