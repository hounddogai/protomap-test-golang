package group

import (
	"testing"
)

func TestReconciliationVarianceStartsInPlanned(t *testing.T) {
	item := NewReconciliationVariance("code-784", "title-32")
	if got, want := item.Status, ReconciliationVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationVarianceMovesToScheduled(t *testing.T) {
	item := NewReconciliationVariance("code-784", "title-32")
	if err := item.MoveTo(ReconciliationVarianceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationVarianceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewReconciliationVariance("code-784", "title-32")
	item.Status = ReconciliationVarianceStatusCancelled
	if err := item.MoveTo(ReconciliationVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryReconciliationVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationVarianceStore()
	item := NewReconciliationVariance("code-784", "title-32")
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
