package allocation

import (
	"testing"
)

func TestCashDrawerAllocationStartsInPlanned(t *testing.T) {
	item := NewCashDrawerAllocation("code-724", "title-243")
	if got, want := item.Status, CashDrawerAllocationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerAllocationMovesToCancelled(t *testing.T) {
	item := NewCashDrawerAllocation("code-724", "title-243")
	if err := item.MoveTo(CashDrawerAllocationStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerAllocationStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerAllocationRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerAllocation("code-724", "title-243")
	item.Status = CashDrawerAllocationStatusCancelled
	if err := item.MoveTo(CashDrawerAllocationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCashDrawerAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerAllocationStore()
	item := NewCashDrawerAllocation("code-724", "title-243")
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

func TestCashDrawerAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerAllocationEngine()
	item := NewCashDrawerAllocation("code-724", "title-243")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
