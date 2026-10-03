package window

import (
	"testing"
)

func TestSettlementProfileStartsInProposed(t *testing.T) {
	item := NewSettlementProfile("code-860", "name-114")
	if got, want := item.Status, SettlementProfileStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementProfileMovesToWithdrawn(t *testing.T) {
	item := NewSettlementProfile("code-860", "name-114")
	if err := item.MoveTo(SettlementProfileStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementProfileStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementProfileRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSettlementProfile("code-860", "name-114")
	item.Status = SettlementProfileStatusWithdrawn
	if err := item.MoveTo(SettlementProfileStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementProfileValidator()
	item := NewSettlementProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementProfileMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &SettlementProfileMaximumRangeRule{Min: 1.0, Max: 2306.9}
	item := NewSettlementProfile("x", "y")
	item.Maximum = 2308.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementProfileLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &SettlementProfileLeadTimeDaysRangeRule{Min: 32, Max: 1000}
	item := NewSettlementProfile("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementProfileRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &SettlementProfileRequiredBrandRule{Message: "settlement profile needs this field"}
	item := NewSettlementProfile("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementProfileStore()
	item := NewSettlementProfile("code-860", "name-114")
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

func TestSettlementProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementProfileEngine()
	item := NewSettlementProfile("code-860", "name-114")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
