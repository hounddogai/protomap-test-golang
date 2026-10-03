package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedDraftStartsInRequested(t *testing.T) {
	item := NewCatalogFeedDraft("code-765", "title-196")
	if got, want := item.Status, CatalogFeedDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedDraftMovesToRevoked(t *testing.T) {
	item := NewCatalogFeedDraft("code-765", "title-196")
	if err := item.MoveTo(CatalogFeedDraftStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedDraftStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewCatalogFeedDraft("code-765", "title-196")
	item.Status = CatalogFeedDraftStatusExpired
	if err := item.MoveTo(CatalogFeedDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCatalogFeedDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedDraftStore()
	item := NewCatalogFeedDraft("code-765", "title-196")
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

func TestCatalogFeedDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedDraftEngine(flags.NewRegistry())
	item := NewCatalogFeedDraft("code-765", "title-196")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedDraft("code-765", "title-196")
	view := ToCatalogFeedDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedDraftViews([]*CatalogFeedDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
