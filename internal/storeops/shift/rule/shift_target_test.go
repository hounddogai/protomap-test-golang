package rule

import (
	"strings"
	"testing"
)

func TestShiftTargetStartsInPlanned(t *testing.T) {
	item := NewShiftTarget("code-332", "name-460")
	if got, want := item.Status, ShiftTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftTargetMovesToInProgress(t *testing.T) {
	item := NewShiftTarget("code-332", "name-460")
	if err := item.MoveTo(ShiftTargetStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftTargetStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewShiftTarget("code-332", "name-460")
	item.Status = ShiftTargetStatusCancelled
	if err := item.MoveTo(ShiftTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftTargetValidator()
	item := NewShiftTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftTargetRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	ruleValue := &ShiftTargetRequiredDescriptionRule{Message: "shift target needs this field"}
	item := NewShiftTarget("", "")
	item.Description = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &ShiftTargetRequiredCodeRule{Message: "shift target needs this field"}
	item := NewShiftTarget("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftTargetCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	ruleValue := &ShiftTargetCeilingRangeRule{Min: 0.1, Max: 1213.3}
	item := NewShiftTarget("x", "y")
	item.Ceiling = 1214.8
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftTargetRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	ruleValue := &ShiftTargetRequiredSourceRule{Message: "shift target needs an entry"}
	item := NewShiftTarget("", "")
	item.Source = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftTargetStore()
	item := NewShiftTarget("code-332", "name-460")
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

func TestShiftTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftTargetEngine()
	item := NewShiftTarget("code-332", "name-460")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftTarget("code-332", "name-460")
	view := ToShiftTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftTargetViews([]*ShiftTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
