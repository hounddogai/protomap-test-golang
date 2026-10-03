package manifest

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementTierStartsInRequested(t *testing.T) {
	item := NewSettlementTier("code-881", "name-565")
	if got, want := item.Status, SettlementTierStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementTierMovesToGranted(t *testing.T) {
	item := NewSettlementTier("code-881", "name-565")
	if err := item.MoveTo(SettlementTierStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementTierStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementTierRejectsMovesFromExpired(t *testing.T) {
	item := NewSettlementTier("code-881", "name-565")
	item.Status = SettlementTierStatusExpired
	if err := item.MoveTo(SettlementTierStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySettlementTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementTierStore()
	item := NewSettlementTier("code-881", "name-565")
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

func TestSettlementTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementTierEngine(flags.NewRegistry())
	item := NewSettlementTier("code-881", "name-565")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
