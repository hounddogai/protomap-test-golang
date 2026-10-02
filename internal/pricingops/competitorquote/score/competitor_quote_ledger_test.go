package score

import (
	"testing"
)

func TestCompetitorQuoteLedgerStartsInOpen(t *testing.T) {
	item := NewCompetitorQuoteLedger("code-17", "title-345")
	if got, want := item.Status, CompetitorQuoteLedgerStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteLedgerMovesToArchived(t *testing.T) {
	item := NewCompetitorQuoteLedger("code-17", "title-345")
	if err := item.MoveTo(CompetitorQuoteLedgerStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteLedgerStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteLedgerRejectsMovesFromArchived(t *testing.T) {
	item := NewCompetitorQuoteLedger("code-17", "title-345")
	item.Status = CompetitorQuoteLedgerStatusArchived
	if err := item.MoveTo(CompetitorQuoteLedgerStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCompetitorQuoteLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteLedgerStore()
	item := NewCompetitorQuoteLedger("code-17", "title-345")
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

func TestCompetitorQuoteLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteLedgerEngine()
	item := NewCompetitorQuoteLedger("code-17", "title-345")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
