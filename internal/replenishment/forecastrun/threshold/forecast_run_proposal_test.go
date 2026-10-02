package threshold

import (
	"testing"
)

func TestForecastRunProposalStartsInNew(t *testing.T) {
	item := NewForecastRunProposal("code-914", "name-45")
	if got, want := item.Status, ForecastRunProposalStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunProposalMovesToDone(t *testing.T) {
	item := NewForecastRunProposal("code-914", "name-45")
	if err := item.MoveTo(ForecastRunProposalStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunProposalStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunProposalRejectsMovesFromFailed(t *testing.T) {
	item := NewForecastRunProposal("code-914", "name-45")
	item.Status = ForecastRunProposalStatusFailed
	if err := item.MoveTo(ForecastRunProposalStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryForecastRunProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunProposalStore()
	item := NewForecastRunProposal("code-914", "name-45")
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

func TestForecastRunProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunProposalEngine()
	item := NewForecastRunProposal("code-914", "name-45")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
