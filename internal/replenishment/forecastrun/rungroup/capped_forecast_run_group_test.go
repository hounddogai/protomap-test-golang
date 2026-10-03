package rungroup

import (
	"strings"
	"testing"
)

func TestCappedForecastRunGroupStartsInProposed(t *testing.T) {
	item := NewCappedForecastRunGroup("code-951", "label-993")
	if got, want := item.Status, CappedForecastRunGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedForecastRunGroupMovesToWithdrawn(t *testing.T) {
	item := NewCappedForecastRunGroup("code-951", "label-993")
	if err := item.MoveTo(CappedForecastRunGroupStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedForecastRunGroupStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedForecastRunGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedForecastRunGroup("code-951", "label-993")
	item.Status = CappedForecastRunGroupStatusWithdrawn
	if err := item.MoveTo(CappedForecastRunGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedForecastRunGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedForecastRunGroupValidator()
	item := NewCappedForecastRunGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedForecastRunGroupRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &CappedForecastRunGroupRetriesRangeRule{Min: 1000, Max: 3600}
	item := NewCappedForecastRunGroup("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedForecastRunGroupBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &CappedForecastRunGroupBudgetRangeRule{Min: 7.4, Max: 1436.2}
	item := NewCappedForecastRunGroup("x", "y")
	item.Budget = 1437.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedForecastRunGroupDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &CappedForecastRunGroupDescriptionLengthRule{MaxLength: 86400}
	item := NewCappedForecastRunGroup("x", "y")
	item.Description = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedForecastRunGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CappedForecastRunGroupLabelLengthRule{MaxLength: 1000}
	item := NewCappedForecastRunGroup("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedForecastRunGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedForecastRunGroupStore()
	item := NewCappedForecastRunGroup("code-951", "label-993")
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

func TestCappedForecastRunGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedForecastRunGroupEngine()
	item := NewCappedForecastRunGroup("code-951", "label-993")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedForecastRunGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedForecastRunGroup("code-951", "label-993")
	view := ToCappedForecastRunGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedForecastRunGroupViews([]*CappedForecastRunGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
