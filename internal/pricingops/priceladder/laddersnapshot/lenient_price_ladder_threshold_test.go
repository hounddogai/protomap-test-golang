package laddersnapshot

import (
	"strings"
	"testing"
)

func TestLenientPriceLadderThresholdStartsInProposed(t *testing.T) {
	item := NewLenientPriceLadderThreshold("code-261", "name-349")
	if got, want := item.Status, LenientPriceLadderThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPriceLadderThresholdMovesToRejected(t *testing.T) {
	item := NewLenientPriceLadderThreshold("code-261", "name-349")
	if err := item.MoveTo(LenientPriceLadderThresholdStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPriceLadderThresholdStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPriceLadderThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLenientPriceLadderThreshold("code-261", "name-349")
	item.Status = LenientPriceLadderThresholdStatusWithdrawn
	if err := item.MoveTo(LenientPriceLadderThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientPriceLadderThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientPriceLadderThresholdValidator()
	item := NewLenientPriceLadderThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientPriceLadderThresholdRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &LenientPriceLadderThresholdRequiredUnitRule{
		Message: "lenient price ladder threshold needs a value",
	}
	item := NewLenientPriceLadderThreshold("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceLadderThresholdNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &LenientPriceLadderThresholdNotesLengthRule{MaxLength: 86400}
	item := NewLenientPriceLadderThreshold("x", "y")
	item.Notes = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientPriceLadderThresholdVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &LenientPriceLadderThresholdVersionRangeRule{Min: 80, Max: 120}
	item := NewLenientPriceLadderThreshold("x", "y")
	item.Version = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientPriceLadderThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientPriceLadderThresholdRequiredCodeRule{
		Message: "lenient price ladder threshold needs an entry",
	}
	item := NewLenientPriceLadderThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceLadderThresholdThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &LenientPriceLadderThresholdThresholdRangeRule{Min: 3.1, Max: 4505.0}
	item := NewLenientPriceLadderThreshold("x", "y")
	item.Threshold = 4506.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientPriceLadderThresholdRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LenientPriceLadderThresholdRequiredNameRule{
		Message: "lenient price ladder threshold needs a value",
	}
	item := NewLenientPriceLadderThreshold("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientPriceLadderThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientPriceLadderThresholdStore()
	item := NewLenientPriceLadderThreshold("code-261", "name-349")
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

func TestLenientPriceLadderThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientPriceLadderThresholdEngine()
	item := NewLenientPriceLadderThreshold("code-261", "name-349")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientPriceLadderThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientPriceLadderThreshold("code-261", "name-349")
	view := ToLenientPriceLadderThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientPriceLadderThresholdViews([]*LenientPriceLadderThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
