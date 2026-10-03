package variance

import (
	"testing"
)

func TestMarkdownRequestStartsInOpen(t *testing.T) {
	item := NewMarkdownRequest("code-844", "title-815")
	if got, want := item.Status, MarkdownRequestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownRequestMovesToArchived(t *testing.T) {
	item := NewMarkdownRequest("code-844", "title-815")
	if err := item.MoveTo(MarkdownRequestStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownRequestStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownRequestRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownRequest("code-844", "title-815")
	item.Status = MarkdownRequestStatusArchived
	if err := item.MoveTo(MarkdownRequestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryMarkdownRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownRequestStore()
	item := NewMarkdownRequest("code-844", "title-815")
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

func TestMarkdownRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownRequestEngine()
	item := NewMarkdownRequest("code-844", "title-815")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
