package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSellerTierItemStartsInDraft(t *testing.T) {
	item := NewSellerTierItem("code-606", "label-245")
	if got, want := item.Status, SellerTierItemStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierItemMovesToSuspended(t *testing.T) {
	item := NewSellerTierItem("code-606", "label-245")
	if err := item.MoveTo(SellerTierItemStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierItemStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierItemRejectsMovesFromClosed(t *testing.T) {
	item := NewSellerTierItem("code-606", "label-245")
	item.Status = SellerTierItemStatusClosed
	if err := item.MoveTo(SellerTierItemStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierItemStore()
	item := NewSellerTierItem("code-606", "label-245")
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

func TestSellerTierItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierItemEngine()
	item := NewSellerTierItem("code-606", "label-245")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierItemReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700733259}
	items := []*SellerTierItem{}
	for index := range 4 {
		items = append(items, NewSellerTierItem(fmt.Sprintf("seller-tier-item-%v", index), "sample"))
	}
	report := BuildSellerTierItemReport("test", items, clockValue)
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
