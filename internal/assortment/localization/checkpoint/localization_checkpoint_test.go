package checkpoint

import (
	"testing"
)

func TestLocalizationCheckpointStartsInRequested(t *testing.T) {
	item := NewLocalizationCheckpoint("code-263", "name-784")
	if got, want := item.Status, LocalizationCheckpointStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationCheckpointMovesToRevoked(t *testing.T) {
	item := NewLocalizationCheckpoint("code-263", "name-784")
	if err := item.MoveTo(LocalizationCheckpointStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationCheckpointStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationCheckpointRejectsMovesFromExpired(t *testing.T) {
	item := NewLocalizationCheckpoint("code-263", "name-784")
	item.Status = LocalizationCheckpointStatusExpired
	if err := item.MoveTo(LocalizationCheckpointStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLocalizationCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationCheckpointStore()
	item := NewLocalizationCheckpoint("code-263", "name-784")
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
