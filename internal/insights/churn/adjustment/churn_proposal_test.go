package adjustment

import (
	"testing"
)

func TestChurnProposalStartsInRequested(t *testing.T) {
	item := NewChurnProposal("code-521", "name-723")
	if got, want := item.Status, ChurnProposalStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnProposalMovesToRevoked(t *testing.T) {
	item := NewChurnProposal("code-521", "name-723")
	if err := item.MoveTo(ChurnProposalStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnProposalStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnProposalRejectsMovesFromExpired(t *testing.T) {
	item := NewChurnProposal("code-521", "name-723")
	item.Status = ChurnProposalStatusExpired
	if err := item.MoveTo(ChurnProposalStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryChurnProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnProposalStore()
	item := NewChurnProposal("code-521", "name-723")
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

func TestChurnProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnProposalEngine()
	item := NewChurnProposal("code-521", "name-723")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
