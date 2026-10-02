package variance

import (
	"testing"
)

func TestCurbsideVarianceStartsInProposed(t *testing.T) {
	item := NewCurbsideVariance("code-183", "label-843")
	if got, want := item.Status, CurbsideVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideVarianceMovesToWithdrawn(t *testing.T) {
	item := NewCurbsideVariance("code-183", "label-843")
	if err := item.MoveTo(CurbsideVarianceStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideVarianceStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCurbsideVariance("code-183", "label-843")
	item.Status = CurbsideVarianceStatusWithdrawn
	if err := item.MoveTo(CurbsideVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCurbsideVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideVarianceStore()
	item := NewCurbsideVariance("code-183", "label-843")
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
