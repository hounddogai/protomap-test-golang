package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardMappingStartsInIdle(t *testing.T) {
	item := NewScorecardMapping("code-805", "label-383")
	if got, want := item.Status, ScorecardMappingStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardMappingMovesToStopped(t *testing.T) {
	item := NewScorecardMapping("code-805", "label-383")
	if err := item.MoveTo(ScorecardMappingStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardMappingStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardMappingRejectsMovesFromStopped(t *testing.T) {
	item := NewScorecardMapping("code-805", "label-383")
	item.Status = ScorecardMappingStatusStopped
	if err := item.MoveTo(ScorecardMappingStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardMappingStore()
	item := NewScorecardMapping("code-805", "label-383")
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

func TestScorecardMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardMappingEngine(flags.NewRegistry())
	item := NewScorecardMapping("code-805", "label-383")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardMapping("code-805", "label-383")
	view := ToScorecardMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardMappingViews([]*ScorecardMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
