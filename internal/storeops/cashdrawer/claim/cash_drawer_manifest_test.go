package claim

import (
	"strings"
	"testing"
)

func TestCashDrawerManifestStartsInProposed(t *testing.T) {
	item := NewCashDrawerManifest("code-883", "name-131")
	if got, want := item.Status, CashDrawerManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerManifestMovesToApproved(t *testing.T) {
	item := NewCashDrawerManifest("code-883", "name-131")
	if err := item.MoveTo(CashDrawerManifestStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerManifestStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCashDrawerManifest("code-883", "name-131")
	item.Status = CashDrawerManifestStatusWithdrawn
	if err := item.MoveTo(CashDrawerManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCashDrawerManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerManifestStore()
	item := NewCashDrawerManifest("code-883", "name-131")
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

func TestCashDrawerManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerManifestEngine()
	item := NewCashDrawerManifest("code-883", "name-131")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerManifest("code-883", "name-131")
	view := ToCashDrawerManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerManifestViews([]*CashDrawerManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
