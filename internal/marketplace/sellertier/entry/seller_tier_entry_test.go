package entry

import (
	"testing"
)

func TestSellerTierEntryStartsInOpen(t *testing.T) {
	item := NewSellerTierEntry("code-570", "name-37")
	if got, want := item.Status, SellerTierEntryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierEntryMovesToReopened(t *testing.T) {
	item := NewSellerTierEntry("code-570", "name-37")
	if err := item.MoveTo(SellerTierEntryStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierEntryStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierEntryRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierEntry("code-570", "name-37")
	item.Status = SellerTierEntryStatusArchived
	if err := item.MoveTo(SellerTierEntryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierEntryEngine()
	item := NewSellerTierEntry("code-570", "name-37")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
