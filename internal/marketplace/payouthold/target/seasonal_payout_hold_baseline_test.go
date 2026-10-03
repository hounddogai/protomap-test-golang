package target

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalPayoutHoldBaselineStartsInRequested(t *testing.T) {
	item := NewSeasonalPayoutHoldBaseline("code-146", "title-156")
	if got, want := item.Status, SeasonalPayoutHoldBaselineStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalPayoutHoldBaselineMovesToRevoked(t *testing.T) {
	item := NewSeasonalPayoutHoldBaseline("code-146", "title-156")
	if err := item.MoveTo(SeasonalPayoutHoldBaselineStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalPayoutHoldBaselineStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalPayoutHoldBaselineRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalPayoutHoldBaseline("code-146", "title-156")
	item.Status = SeasonalPayoutHoldBaselineStatusExpired
	if err := item.MoveTo(SeasonalPayoutHoldBaselineStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySeasonalPayoutHoldBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalPayoutHoldBaselineStore()
	item := NewSeasonalPayoutHoldBaseline("code-146", "title-156")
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

func TestSeasonalPayoutHoldBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalPayoutHoldBaselineEngine(flags.NewRegistry())
	item := NewSeasonalPayoutHoldBaseline("code-146", "title-156")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
