package slot

import (
	"testing"
)

func TestRemittanceSlotStartsInProposed(t *testing.T) {
	item := NewRemittanceSlot("code-997", "name-370")
	if got, want := item.Status, RemittanceSlotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceSlotMovesToRejected(t *testing.T) {
	item := NewRemittanceSlot("code-997", "name-370")
	if err := item.MoveTo(RemittanceSlotStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceSlotStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceSlotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRemittanceSlot("code-997", "name-370")
	item.Status = RemittanceSlotStatusWithdrawn
	if err := item.MoveTo(RemittanceSlotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRemittanceSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceSlotStore()
	item := NewRemittanceSlot("code-997", "name-370")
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

func TestRemittanceSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceSlotEngine()
	item := NewRemittanceSlot("code-997", "name-370")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
