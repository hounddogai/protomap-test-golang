package slot

import (
	"strings"
	"testing"
)

func TestAdaptiveBuyBoxCheckpointStartsInIdle(t *testing.T) {
	item := NewAdaptiveBuyBoxCheckpoint("code-967", "label-594")
	if got, want := item.Status, AdaptiveBuyBoxCheckpointStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveBuyBoxCheckpointMovesToReady(t *testing.T) {
	item := NewAdaptiveBuyBoxCheckpoint("code-967", "label-594")
	if err := item.MoveTo(AdaptiveBuyBoxCheckpointStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveBuyBoxCheckpointStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveBuyBoxCheckpointRejectsMovesFromStopped(t *testing.T) {
	item := NewAdaptiveBuyBoxCheckpoint("code-967", "label-594")
	item.Status = AdaptiveBuyBoxCheckpointStatusStopped
	if err := item.MoveTo(AdaptiveBuyBoxCheckpointStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveBuyBoxCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveBuyBoxCheckpointStore()
	item := NewAdaptiveBuyBoxCheckpoint("code-967", "label-594")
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

func TestAdaptiveBuyBoxCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveBuyBoxCheckpoint("code-967", "label-594")
	view := ToAdaptiveBuyBoxCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveBuyBoxCheckpointViews([]*AdaptiveBuyBoxCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
