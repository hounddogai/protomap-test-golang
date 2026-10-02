package manifest

import (
	"testing"
)

func TestAdaptiveAttributionSnapshotStartsInPlanned(t *testing.T) {
	item := NewAdaptiveAttributionSnapshot("code-170", "label-220")
	if got, want := item.Status, AdaptiveAttributionSnapshotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveAttributionSnapshotMovesToInProgress(t *testing.T) {
	item := NewAdaptiveAttributionSnapshot("code-170", "label-220")
	if err := item.MoveTo(AdaptiveAttributionSnapshotStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveAttributionSnapshotStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveAttributionSnapshotRejectsMovesFromCancelled(t *testing.T) {
	item := NewAdaptiveAttributionSnapshot("code-170", "label-220")
	item.Status = AdaptiveAttributionSnapshotStatusCancelled
	if err := item.MoveTo(AdaptiveAttributionSnapshotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveAttributionSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveAttributionSnapshotStore()
	item := NewAdaptiveAttributionSnapshot("code-170", "label-220")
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
