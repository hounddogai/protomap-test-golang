package manifest

import (
	"testing"
)

func TestWeightedAccrualAdjustmentStartsInPlanned(t *testing.T) {
	item := NewWeightedAccrualAdjustment("code-156", "title-473")
	if got, want := item.Status, WeightedAccrualAdjustmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedAccrualAdjustmentMovesToInProgress(t *testing.T) {
	item := NewWeightedAccrualAdjustment("code-156", "title-473")
	if err := item.MoveTo(WeightedAccrualAdjustmentStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedAccrualAdjustmentStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedAccrualAdjustmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewWeightedAccrualAdjustment("code-156", "title-473")
	item.Status = WeightedAccrualAdjustmentStatusCancelled
	if err := item.MoveTo(WeightedAccrualAdjustmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWeightedAccrualAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedAccrualAdjustmentStore()
	item := NewWeightedAccrualAdjustment("code-156", "title-473")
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
