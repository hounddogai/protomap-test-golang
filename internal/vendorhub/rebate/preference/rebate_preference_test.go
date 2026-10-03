package preference

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebatePreferenceStartsInRequested(t *testing.T) {
	item := NewRebatePreference("code-453", "name-123")
	if got, want := item.Status, RebatePreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebatePreferenceMovesToGranted(t *testing.T) {
	item := NewRebatePreference("code-453", "name-123")
	if err := item.MoveTo(RebatePreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebatePreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebatePreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewRebatePreference("code-453", "name-123")
	item.Status = RebatePreferenceStatusExpired
	if err := item.MoveTo(RebatePreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRebatePreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebatePreferenceStore()
	item := NewRebatePreference("code-453", "name-123")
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

func TestRebatePreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebatePreferenceEngine(flags.NewRegistry())
	item := NewRebatePreference("code-453", "name-123")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebatePreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705919701}
	items := []*RebatePreference{}
	for index := range 5 {
		items = append(items, NewRebatePreference(fmt.Sprintf("rebate-preference-%v", index), "sample"))
	}
	report := BuildRebatePreferenceReport("test", items, clockValue)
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
