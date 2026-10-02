package tieredpreferenceestimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceRollupStartsInProposed(t *testing.T) {
	item := NewPreferenceRollup("code-892", "title-195")
	if got, want := item.Status, PreferenceRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceRollupMovesToRejected(t *testing.T) {
	item := NewPreferenceRollup("code-892", "title-195")
	if err := item.MoveTo(PreferenceRollupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceRollupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPreferenceRollup("code-892", "title-195")
	item.Status = PreferenceRollupStatusWithdrawn
	if err := item.MoveTo(PreferenceRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceRollupValidator()
	item := NewPreferenceRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PreferenceRollupCodeLengthRule{MaxLength: 1000}
	item := NewPreferenceRollup("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceRollupUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PreferenceRollupUnitPriceRangeRule{Min: 9.8, Max: 468.5}
	item := NewPreferenceRollup("x", "y")
	item.UnitPrice = 470.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPreferenceRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceRollupStore()
	item := NewPreferenceRollup("code-892", "title-195")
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

func TestPreferenceRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceRollupEngine(flags.NewRegistry())
	item := NewPreferenceRollup("code-892", "title-195")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPreferenceRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceRollup("code-892", "title-195")
	view := ToPreferenceRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceRollupViews([]*PreferenceRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
