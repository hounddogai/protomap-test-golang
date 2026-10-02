package fallbackbasketadjustment

import (
	"testing"
)

func TestLegacyBasketPlanStartsInProposed(t *testing.T) {
	item := NewLegacyBasketPlan("code-665", "name-438")
	if got, want := item.Status, LegacyBasketPlanStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyBasketPlanMovesToApproved(t *testing.T) {
	item := NewLegacyBasketPlan("code-665", "name-438")
	if err := item.MoveTo(LegacyBasketPlanStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyBasketPlanStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyBasketPlanRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLegacyBasketPlan("code-665", "name-438")
	item.Status = LegacyBasketPlanStatusWithdrawn
	if err := item.MoveTo(LegacyBasketPlanStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLegacyBasketPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyBasketPlanStore()
	item := NewLegacyBasketPlan("code-665", "name-438")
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
