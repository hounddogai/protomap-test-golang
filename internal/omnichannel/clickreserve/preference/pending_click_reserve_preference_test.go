package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingClickReservePreferenceStartsInIdle(t *testing.T) {
	item := NewPendingClickReservePreference("code-534", "label-884")
	if got, want := item.Status, PendingClickReservePreferenceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingClickReservePreferenceMovesToWarming(t *testing.T) {
	item := NewPendingClickReservePreference("code-534", "label-884")
	if err := item.MoveTo(PendingClickReservePreferenceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingClickReservePreferenceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingClickReservePreferenceRejectsMovesFromStopped(t *testing.T) {
	item := NewPendingClickReservePreference("code-534", "label-884")
	item.Status = PendingClickReservePreferenceStatusStopped
	if err := item.MoveTo(PendingClickReservePreferenceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPendingClickReservePreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingClickReservePreferenceStore()
	item := NewPendingClickReservePreference("code-534", "label-884")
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

func TestPendingClickReservePreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingClickReservePreferenceEngine(flags.NewRegistry())
	item := NewPendingClickReservePreference("code-534", "label-884")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingClickReservePreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingClickReservePreference("code-534", "label-884")
	view := ToPendingClickReservePreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingClickReservePreferenceViews([]*PendingClickReservePreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
