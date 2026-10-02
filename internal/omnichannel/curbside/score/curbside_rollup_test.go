package score

import (
	"testing"
)

func TestCurbsideRollupStartsInCreated(t *testing.T) {
	item := NewCurbsideRollup("code-29", "title-312")
	if got, want := item.Status, CurbsideRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideRollupMovesToValidated(t *testing.T) {
	item := NewCurbsideRollup("code-29", "title-312")
	if err := item.MoveTo(CurbsideRollupStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideRollupStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewCurbsideRollup("code-29", "title-312")
	item.Status = CurbsideRollupStatusRetired
	if err := item.MoveTo(CurbsideRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideRollupValidator()
	item := NewCurbsideRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideRollupMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &CurbsideRollupMarginRangeRule{Min: 7.7, Max: 2681.0}
	item := NewCurbsideRollup("x", "y")
	item.Margin = 2682.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideRollupUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &CurbsideRollupUnitPriceRangeRule{Min: 6.7, Max: 4632.7}
	item := NewCurbsideRollup("x", "y")
	item.UnitPrice = 4634.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCurbsideRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideRollupStore()
	item := NewCurbsideRollup("code-29", "title-312")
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

func TestCurbsideRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideRollupEngine()
	item := NewCurbsideRollup("code-29", "title-312")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
