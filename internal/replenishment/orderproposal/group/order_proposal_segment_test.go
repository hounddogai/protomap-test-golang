package group

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOrderProposalSegmentStartsInOpen(t *testing.T) {
	item := NewOrderProposalSegment("code-18", "name-319")
	if got, want := item.Status, OrderProposalSegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalSegmentMovesToArchived(t *testing.T) {
	item := NewOrderProposalSegment("code-18", "name-319")
	if err := item.MoveTo(OrderProposalSegmentStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalSegmentStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalSegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewOrderProposalSegment("code-18", "name-319")
	item.Status = OrderProposalSegmentStatusArchived
	if err := item.MoveTo(OrderProposalSegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryOrderProposalSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalSegmentStore()
	item := NewOrderProposalSegment("code-18", "name-319")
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

func TestOrderProposalSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalSegmentEngine(flags.NewRegistry())
	item := NewOrderProposalSegment("code-18", "name-319")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
