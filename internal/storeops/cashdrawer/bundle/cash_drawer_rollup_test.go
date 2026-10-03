package bundle

import (
	"strings"
	"testing"
)

func TestCashDrawerRollupStartsInIdle(t *testing.T) {
	item := NewCashDrawerRollup("code-456", "name-888")
	if got, want := item.Status, CashDrawerRollupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerRollupMovesToWarming(t *testing.T) {
	item := NewCashDrawerRollup("code-456", "name-888")
	if err := item.MoveTo(CashDrawerRollupStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerRollupStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerRollupRejectsMovesFromStopped(t *testing.T) {
	item := NewCashDrawerRollup("code-456", "name-888")
	item.Status = CashDrawerRollupStatusStopped
	if err := item.MoveTo(CashDrawerRollupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCashDrawerRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerRollupStore()
	item := NewCashDrawerRollup("code-456", "name-888")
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

func TestCashDrawerRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerRollup("code-456", "name-888")
	view := ToCashDrawerRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerRollupViews([]*CashDrawerRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
