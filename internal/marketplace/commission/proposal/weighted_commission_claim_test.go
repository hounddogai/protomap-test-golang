package proposal

import (
	"testing"
)

func TestWeightedCommissionClaimStartsInPlanned(t *testing.T) {
	item := NewWeightedCommissionClaim("code-509", "title-498")
	if got, want := item.Status, WeightedCommissionClaimStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedCommissionClaimMovesToCompleted(t *testing.T) {
	item := NewWeightedCommissionClaim("code-509", "title-498")
	if err := item.MoveTo(WeightedCommissionClaimStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedCommissionClaimStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedCommissionClaimRejectsMovesFromCancelled(t *testing.T) {
	item := NewWeightedCommissionClaim("code-509", "title-498")
	item.Status = WeightedCommissionClaimStatusCancelled
	if err := item.MoveTo(WeightedCommissionClaimStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWeightedCommissionClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedCommissionClaimStore()
	item := NewWeightedCommissionClaim("code-509", "title-498")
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
