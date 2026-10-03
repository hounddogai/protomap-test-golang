package entry

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCashDrawerMappingStartsInPlanned(t *testing.T) {
	item := NewCashDrawerMapping("code-102", "name-919")
	if got, want := item.Status, CashDrawerMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerMappingMovesToCompleted(t *testing.T) {
	item := NewCashDrawerMapping("code-102", "name-919")
	if err := item.MoveTo(CashDrawerMappingStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerMappingStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerMapping("code-102", "name-919")
	item.Status = CashDrawerMappingStatusCancelled
	if err := item.MoveTo(CashDrawerMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCashDrawerMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerMappingStore()
	item := NewCashDrawerMapping("code-102", "name-919")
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

func TestCashDrawerMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerMappingEngine(flags.NewRegistry())
	item := NewCashDrawerMapping("code-102", "name-919")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerMapping("code-102", "name-919")
	view := ToCashDrawerMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerMappingViews([]*CashDrawerMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
