package budget

import (
	"testing"
)

func TestForecastRunBudgetStartsInProposed(t *testing.T) {
	item := NewForecastRunBudget("code-705", "title-986")
	if got, want := item.Status, ForecastRunBudgetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunBudgetMovesToApproved(t *testing.T) {
	item := NewForecastRunBudget("code-705", "title-986")
	if err := item.MoveTo(ForecastRunBudgetStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunBudgetStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunBudgetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewForecastRunBudget("code-705", "title-986")
	item.Status = ForecastRunBudgetStatusWithdrawn
	if err := item.MoveTo(ForecastRunBudgetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryForecastRunBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunBudgetStore()
	item := NewForecastRunBudget("code-705", "title-986")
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

func TestForecastRunBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunBudgetEngine()
	item := NewForecastRunBudget("code-705", "title-986")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
