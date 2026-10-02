package policy

import (
	"strings"
	"testing"
)

func TestShipFromStoreAdjustmentStartsInCreated(t *testing.T) {
	item := NewShipFromStoreAdjustment("code-950", "title-741")
	if got, want := item.Status, ShipFromStoreAdjustmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreAdjustmentMovesToRetired(t *testing.T) {
	item := NewShipFromStoreAdjustment("code-950", "title-741")
	if err := item.MoveTo(ShipFromStoreAdjustmentStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreAdjustmentStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAdjustmentRejectsMovesFromRetired(t *testing.T) {
	item := NewShipFromStoreAdjustment("code-950", "title-741")
	item.Status = ShipFromStoreAdjustmentStatusRetired
	if err := item.MoveTo(ShipFromStoreAdjustmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryShipFromStoreAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreAdjustmentStore()
	item := NewShipFromStoreAdjustment("code-950", "title-741")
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

func TestShipFromStoreAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreAdjustmentEngine()
	item := NewShipFromStoreAdjustment("code-950", "title-741")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreAdjustment("code-950", "title-741")
	view := ToShipFromStoreAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreAdjustmentViews([]*ShipFromStoreAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
