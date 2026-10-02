package segment

import (
	"strings"
	"testing"
)

func TestPromoPlanWindowStartsInOpen(t *testing.T) {
	item := NewPromoPlanWindow("code-84", "label-214")
	if got, want := item.Status, PromoPlanWindowStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanWindowMovesToInReview(t *testing.T) {
	item := NewPromoPlanWindow("code-84", "label-214")
	if err := item.MoveTo(PromoPlanWindowStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanWindowStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanWindowRejectsMovesFromArchived(t *testing.T) {
	item := NewPromoPlanWindow("code-84", "label-214")
	item.Status = PromoPlanWindowStatusArchived
	if err := item.MoveTo(PromoPlanWindowStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPromoPlanWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanWindowStore()
	item := NewPromoPlanWindow("code-84", "label-214")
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

func TestPromoPlanWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanWindow("code-84", "label-214")
	view := ToPromoPlanWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanWindowViews([]*PromoPlanWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
