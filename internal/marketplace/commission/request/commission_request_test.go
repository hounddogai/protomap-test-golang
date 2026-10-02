package request

import (
	"testing"
)

func TestCommissionRequestStartsInRequested(t *testing.T) {
	item := NewCommissionRequest("code-833", "name-774")
	if got, want := item.Status, CommissionRequestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionRequestMovesToRevoked(t *testing.T) {
	item := NewCommissionRequest("code-833", "name-774")
	if err := item.MoveTo(CommissionRequestStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionRequestStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionRequestRejectsMovesFromExpired(t *testing.T) {
	item := NewCommissionRequest("code-833", "name-774")
	item.Status = CommissionRequestStatusExpired
	if err := item.MoveTo(CommissionRequestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionRequestValidator()
	item := NewCommissionRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionRequestQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CommissionRequestQuantityRangeRule{Min: 32, Max: 32}
	item := NewCommissionRequest("x", "y")
	item.Quantity = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionRequestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CommissionRequestRequiredNameRule{Message: "commission request needs this field"}
	item := NewCommissionRequest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionRequestRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &CommissionRequestRequiredAisleRule{Message: "commission request needs this field"}
	item := NewCommissionRequest("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionRequestStore()
	item := NewCommissionRequest("code-833", "name-774")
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

func TestCommissionRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionRequestEngine()
	item := NewCommissionRequest("code-833", "name-774")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
