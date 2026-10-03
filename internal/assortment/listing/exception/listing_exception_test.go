package exception

import (
	"strings"
	"testing"
)

func TestListingExceptionStartsInPlanned(t *testing.T) {
	item := NewListingException("code-395", "name-21")
	if got, want := item.Status, ListingExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingExceptionMovesToScheduled(t *testing.T) {
	item := NewListingException("code-395", "name-21")
	if err := item.MoveTo(ListingExceptionStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingExceptionStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingException("code-395", "name-21")
	item.Status = ListingExceptionStatusCancelled
	if err := item.MoveTo(ListingExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryListingExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingExceptionStore()
	item := NewListingException("code-395", "name-21")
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

func TestListingExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingExceptionEngine()
	item := NewListingException("code-395", "name-21")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingException("code-395", "name-21")
	view := ToListingExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingExceptionViews([]*ListingException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
