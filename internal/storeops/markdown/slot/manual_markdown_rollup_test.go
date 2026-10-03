package slot

import (
	"testing"
)

func TestManualMarkdownRollupStartsInIdle(t *testing.T) {
	item := NewManualMarkdownRollup("code-244", "title-775")
	if got, want := item.Status, ManualMarkdownRollupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualMarkdownRollupMovesToReady(t *testing.T) {
	item := NewManualMarkdownRollup("code-244", "title-775")
	if err := item.MoveTo(ManualMarkdownRollupStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualMarkdownRollupStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualMarkdownRollupRejectsMovesFromStopped(t *testing.T) {
	item := NewManualMarkdownRollup("code-244", "title-775")
	item.Status = ManualMarkdownRollupStatusStopped
	if err := item.MoveTo(ManualMarkdownRollupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryManualMarkdownRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualMarkdownRollupStore()
	item := NewManualMarkdownRollup("code-244", "title-775")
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
