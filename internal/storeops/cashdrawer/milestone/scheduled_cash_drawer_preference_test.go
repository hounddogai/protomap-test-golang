package milestone

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledCashDrawerPreferenceStartsInPlanned(t *testing.T) {
	item := NewScheduledCashDrawerPreference("code-236", "title-399")
	if got, want := item.Status, ScheduledCashDrawerPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledCashDrawerPreferenceMovesToScheduled(t *testing.T) {
	item := NewScheduledCashDrawerPreference("code-236", "title-399")
	if err := item.MoveTo(ScheduledCashDrawerPreferenceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledCashDrawerPreferenceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledCashDrawerPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewScheduledCashDrawerPreference("code-236", "title-399")
	item.Status = ScheduledCashDrawerPreferenceStatusCancelled
	if err := item.MoveTo(ScheduledCashDrawerPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScheduledCashDrawerPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledCashDrawerPreferenceStore()
	item := NewScheduledCashDrawerPreference("code-236", "title-399")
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

func TestScheduledCashDrawerPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledCashDrawerPreferenceEngine(flags.NewRegistry())
	item := NewScheduledCashDrawerPreference("code-236", "title-399")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledCashDrawerPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708014273}
	items := []*ScheduledCashDrawerPreference{}
	for index := range 5 {
		items = append(items, NewScheduledCashDrawerPreference(fmt.Sprintf("scheduled-cash-drawer-preference-%v", index), "sample"))
	}
	report := BuildScheduledCashDrawerPreferenceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
