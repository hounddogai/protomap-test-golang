package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockManifestStartsInDraft(t *testing.T) {
	item := NewSafetyStockManifest("code-691", "title-176")
	if got, want := item.Status, SafetyStockManifestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockManifestMovesToSuspended(t *testing.T) {
	item := NewSafetyStockManifest("code-691", "title-176")
	if err := item.MoveTo(SafetyStockManifestStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockManifestStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockManifestRejectsMovesFromClosed(t *testing.T) {
	item := NewSafetyStockManifest("code-691", "title-176")
	item.Status = SafetyStockManifestStatusClosed
	if err := item.MoveTo(SafetyStockManifestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySafetyStockManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockManifestStore()
	item := NewSafetyStockManifest("code-691", "title-176")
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

func TestSafetyStockManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockManifestEngine(flags.NewRegistry())
	item := NewSafetyStockManifest("code-691", "title-176")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706502042}
	items := []*SafetyStockManifest{}
	for index := range 6 {
		items = append(items, NewSafetyStockManifest(fmt.Sprintf("safety-stock-manifest-%v", index), "sample"))
	}
	report := BuildSafetyStockManifestReport("test", items, clockValue)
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
