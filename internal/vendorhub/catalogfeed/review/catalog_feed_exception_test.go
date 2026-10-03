package review

import (
	"testing"
)

func TestCatalogFeedExceptionStartsInPlanned(t *testing.T) {
	item := NewCatalogFeedException("code-969", "title-559")
	if got, want := item.Status, CatalogFeedExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedExceptionMovesToCancelled(t *testing.T) {
	item := NewCatalogFeedException("code-969", "title-559")
	if err := item.MoveTo(CatalogFeedExceptionStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedExceptionStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewCatalogFeedException("code-969", "title-559")
	item.Status = CatalogFeedExceptionStatusCancelled
	if err := item.MoveTo(CatalogFeedExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCatalogFeedExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedExceptionStore()
	item := NewCatalogFeedException("code-969", "title-559")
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
