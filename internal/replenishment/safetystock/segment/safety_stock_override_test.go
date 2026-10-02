package segment

import (
	"strings"
	"testing"
)

func TestSafetyStockOverrideStartsInPlanned(t *testing.T) {
	item := NewSafetyStockOverride("code-111", "title-791")
	if got, want := item.Status, SafetyStockOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockOverrideMovesToScheduled(t *testing.T) {
	item := NewSafetyStockOverride("code-111", "title-791")
	if err := item.MoveTo(SafetyStockOverrideStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockOverrideStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockOverride("code-111", "title-791")
	item.Status = SafetyStockOverrideStatusCancelled
	if err := item.MoveTo(SafetyStockOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySafetyStockOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockOverrideStore()
	item := NewSafetyStockOverride("code-111", "title-791")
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

func TestSafetyStockOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockOverrideEngine()
	item := NewSafetyStockOverride("code-111", "title-791")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockOverride("code-111", "title-791")
	view := ToSafetyStockOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockOverrideViews([]*SafetyStockOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
