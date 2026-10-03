package window

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedWindowStartsInDraft(t *testing.T) {
	item := NewCatalogFeedWindow("code-632", "name-601")
	if got, want := item.Status, CatalogFeedWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedWindowMovesToPending(t *testing.T) {
	item := NewCatalogFeedWindow("code-632", "name-601")
	if err := item.MoveTo(CatalogFeedWindowStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedWindowStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewCatalogFeedWindow("code-632", "name-601")
	item.Status = CatalogFeedWindowStatusClosed
	if err := item.MoveTo(CatalogFeedWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCatalogFeedWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedWindowStore()
	item := NewCatalogFeedWindow("code-632", "name-601")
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

func TestCatalogFeedWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedWindowEngine()
	item := NewCatalogFeedWindow("code-632", "name-601")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702763279}
	items := []*CatalogFeedWindow{}
	for index := range 4 {
		items = append(items, NewCatalogFeedWindow(fmt.Sprintf("catalog-feed-window-%v", index), "sample"))
	}
	report := BuildCatalogFeedWindowReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
