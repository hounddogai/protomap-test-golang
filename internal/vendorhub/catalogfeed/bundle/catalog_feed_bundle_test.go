package bundle

import (
	"testing"
)

func TestCatalogFeedBundleStartsInCreated(t *testing.T) {
	item := NewCatalogFeedBundle("code-174", "label-861")
	if got, want := item.Status, CatalogFeedBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedBundleMovesToValidated(t *testing.T) {
	item := NewCatalogFeedBundle("code-174", "label-861")
	if err := item.MoveTo(CatalogFeedBundleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedBundleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewCatalogFeedBundle("code-174", "label-861")
	item.Status = CatalogFeedBundleStatusRetired
	if err := item.MoveTo(CatalogFeedBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCatalogFeedBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedBundleStore()
	item := NewCatalogFeedBundle("code-174", "label-861")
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
