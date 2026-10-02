package segment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookSegmentStartsInDraft(t *testing.T) {
	item := NewLookbookSegment("code-676", "name-782")
	if got, want := item.Status, LookbookSegmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookSegmentMovesToClosed(t *testing.T) {
	item := NewLookbookSegment("code-676", "name-782")
	if err := item.MoveTo(LookbookSegmentStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookSegmentStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookSegmentRejectsMovesFromClosed(t *testing.T) {
	item := NewLookbookSegment("code-676", "name-782")
	item.Status = LookbookSegmentStatusClosed
	if err := item.MoveTo(LookbookSegmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLookbookSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookSegmentStore()
	item := NewLookbookSegment("code-676", "name-782")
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

func TestLookbookSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookSegmentEngine(flags.NewRegistry())
	item := NewLookbookSegment("code-676", "name-782")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookSegment("code-676", "name-782")
	view := ToLookbookSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookSegmentViews([]*LookbookSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
