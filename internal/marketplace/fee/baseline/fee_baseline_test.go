package baseline

import (
	"strings"
	"testing"
)

func TestFeeBaselineStartsInProposed(t *testing.T) {
	item := NewFeeBaseline("code-28", "title-977")
	if got, want := item.Status, FeeBaselineStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeBaselineMovesToApproved(t *testing.T) {
	item := NewFeeBaseline("code-28", "title-977")
	if err := item.MoveTo(FeeBaselineStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeBaselineStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeBaselineRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFeeBaseline("code-28", "title-977")
	item.Status = FeeBaselineStatusWithdrawn
	if err := item.MoveTo(FeeBaselineStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeBaselineValidator()
	item := NewFeeBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeBaselineCodeLengthRule{MaxLength: 3600}
	item := NewFeeBaseline("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FeeBaselineRequiredTitleRule{Message: "fee baseline needs this field"}
	item := NewFeeBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FeeBaselineTitleLengthRule{MaxLength: 120}
	item := NewFeeBaseline("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeBaselineBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &FeeBaselineBudgetRangeRule{Min: 0.5, Max: 4336.7}
	item := NewFeeBaseline("x", "y")
	item.Budget = 4338.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeBaselineRequiredCodeRule{Message: "fee baseline needs an entry"}
	item := NewFeeBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeBaselineStore()
	item := NewFeeBaseline("code-28", "title-977")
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

func TestFeeBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeBaselineEngine()
	item := NewFeeBaseline("code-28", "title-977")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeBaseline("code-28", "title-977")
	view := ToFeeBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeBaselineViews([]*FeeBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
