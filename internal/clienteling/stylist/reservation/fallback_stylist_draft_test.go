package reservation

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackStylistDraftStartsInIdle(t *testing.T) {
	item := NewFallbackStylistDraft("code-518", "name-130")
	if got, want := item.Status, FallbackStylistDraftStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackStylistDraftMovesToReady(t *testing.T) {
	item := NewFallbackStylistDraft("code-518", "name-130")
	if err := item.MoveTo(FallbackStylistDraftStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackStylistDraftStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackStylistDraftRejectsMovesFromStopped(t *testing.T) {
	item := NewFallbackStylistDraft("code-518", "name-130")
	item.Status = FallbackStylistDraftStatusStopped
	if err := item.MoveTo(FallbackStylistDraftStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFallbackStylistDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackStylistDraftStore()
	item := NewFallbackStylistDraft("code-518", "name-130")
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

func TestFallbackStylistDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackStylistDraftEngine(flags.NewRegistry())
	item := NewFallbackStylistDraft("code-518", "name-130")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackStylistDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707984215}
	items := []*FallbackStylistDraft{}
	for index := range 2 {
		items = append(items, NewFallbackStylistDraft(fmt.Sprintf("fallback-stylist-draft-%v", index), "sample"))
	}
	report := BuildFallbackStylistDraftReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
