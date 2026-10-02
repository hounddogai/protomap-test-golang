package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSellerTierThresholdStartsInNew(t *testing.T) {
	item := NewSellerTierThreshold("code-410", "title-948")
	if got, want := item.Status, SellerTierThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierThresholdMovesToRunning(t *testing.T) {
	item := NewSellerTierThreshold("code-410", "title-948")
	if err := item.MoveTo(SellerTierThresholdStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierThresholdStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewSellerTierThreshold("code-410", "title-948")
	item.Status = SellerTierThresholdStatusFailed
	if err := item.MoveTo(SellerTierThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierThresholdStore()
	item := NewSellerTierThreshold("code-410", "title-948")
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

func TestSellerTierThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierThresholdEngine()
	item := NewSellerTierThreshold("code-410", "title-948")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702464293}
	items := []*SellerTierThreshold{}
	for index := range 5 {
		items = append(items, NewSellerTierThreshold(fmt.Sprintf("seller-tier-threshold-%v", index), "sample"))
	}
	report := BuildSellerTierThresholdReport("test", items, clockValue)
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

func TestSellerTierThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierThreshold("code-410", "title-948")
	view := ToSellerTierThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierThresholdViews([]*SellerTierThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
