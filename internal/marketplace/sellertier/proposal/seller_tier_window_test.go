package proposal

import (
	"strings"
	"testing"
)

func TestSellerTierWindowStartsInProposed(t *testing.T) {
	item := NewSellerTierWindow("code-591", "name-115")
	if got, want := item.Status, SellerTierWindowStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierWindowMovesToApproved(t *testing.T) {
	item := NewSellerTierWindow("code-591", "name-115")
	if err := item.MoveTo(SellerTierWindowStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierWindowStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierWindowRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSellerTierWindow("code-591", "name-115")
	item.Status = SellerTierWindowStatusWithdrawn
	if err := item.MoveTo(SellerTierWindowStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierWindowStore()
	item := NewSellerTierWindow("code-591", "name-115")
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

func TestSellerTierWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierWindowEngine()
	item := NewSellerTierWindow("code-591", "name-115")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierWindow("code-591", "name-115")
	view := ToSellerTierWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierWindowViews([]*SellerTierWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
