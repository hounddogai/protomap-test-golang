package tier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveDemandCycleStartsInProposed(t *testing.T) {
	item := NewAdaptiveDemandCycle("code-152", "title-513")
	if got, want := item.Status, AdaptiveDemandCycleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveDemandCycleMovesToRejected(t *testing.T) {
	item := NewAdaptiveDemandCycle("code-152", "title-513")
	if err := item.MoveTo(AdaptiveDemandCycleStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveDemandCycleStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveDemandCycleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptiveDemandCycle("code-152", "title-513")
	item.Status = AdaptiveDemandCycleStatusWithdrawn
	if err := item.MoveTo(AdaptiveDemandCycleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveDemandCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveDemandCycleStore()
	item := NewAdaptiveDemandCycle("code-152", "title-513")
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

func TestAdaptiveDemandCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveDemandCycleEngine(flags.NewRegistry())
	item := NewAdaptiveDemandCycle("code-152", "title-513")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveDemandCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveDemandCycle("code-152", "title-513")
	view := ToAdaptiveDemandCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveDemandCycleViews([]*AdaptiveDemandCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
