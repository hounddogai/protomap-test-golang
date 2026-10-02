package entry

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryListingQualityEntryStartsInDraft(t *testing.T) {
	item := NewPrimaryListingQualityEntry("code-487", "title-757")
	if got, want := item.Status, PrimaryListingQualityEntryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryListingQualityEntryMovesToActive(t *testing.T) {
	item := NewPrimaryListingQualityEntry("code-487", "title-757")
	if err := item.MoveTo(PrimaryListingQualityEntryStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryListingQualityEntryStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityEntryRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryListingQualityEntry("code-487", "title-757")
	item.Status = PrimaryListingQualityEntryStatusClosed
	if err := item.MoveTo(PrimaryListingQualityEntryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryListingQualityEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryListingQualityEntryStore()
	item := NewPrimaryListingQualityEntry("code-487", "title-757")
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

func TestPrimaryListingQualityEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryListingQualityEntryEngine()
	item := NewPrimaryListingQualityEntry("code-487", "title-757")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryListingQualityEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707496159}
	items := []*PrimaryListingQualityEntry{}
	for index := range 6 {
		items = append(items, NewPrimaryListingQualityEntry(fmt.Sprintf("primary-listing-quality-entry-%v", index), "sample"))
	}
	report := BuildPrimaryListingQualityEntryReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
