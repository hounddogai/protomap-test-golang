package overrideitem

import (
	"strings"
	"testing"
)

func TestSellerTierOverrideStartsInOpen(t *testing.T) {
	item := NewSellerTierOverride("code-832", "name-8")
	if got, want := item.Status, SellerTierOverrideStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierOverrideMovesToArchived(t *testing.T) {
	item := NewSellerTierOverride("code-832", "name-8")
	if err := item.MoveTo(SellerTierOverrideStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierOverrideStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierOverrideRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierOverride("code-832", "name-8")
	item.Status = SellerTierOverrideStatusArchived
	if err := item.MoveTo(SellerTierOverrideStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierOverrideStore()
	item := NewSellerTierOverride("code-832", "name-8")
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

func TestSellerTierOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierOverrideEngine()
	item := NewSellerTierOverride("code-832", "name-8")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierOverride("code-832", "name-8")
	view := ToSellerTierOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierOverrideViews([]*SellerTierOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
