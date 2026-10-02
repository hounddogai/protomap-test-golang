package snapshot

import (
	"testing"
)

func TestFeePreferenceStartsInCreated(t *testing.T) {
	item := NewFeePreference("code-645", "title-937")
	if got, want := item.Status, FeePreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeePreferenceMovesToPublished(t *testing.T) {
	item := NewFeePreference("code-645", "title-937")
	if err := item.MoveTo(FeePreferenceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeePreferenceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeePreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewFeePreference("code-645", "title-937")
	item.Status = FeePreferenceStatusRetired
	if err := item.MoveTo(FeePreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFeePreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeePreferenceStore()
	item := NewFeePreference("code-645", "title-937")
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
