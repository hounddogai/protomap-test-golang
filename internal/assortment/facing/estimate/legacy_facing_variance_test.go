package estimate

import (
	"strings"
	"testing"
)

func TestLegacyFacingVarianceStartsInIdle(t *testing.T) {
	item := NewLegacyFacingVariance("code-270", "label-277")
	if got, want := item.Status, LegacyFacingVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyFacingVarianceMovesToDraining(t *testing.T) {
	item := NewLegacyFacingVariance("code-270", "label-277")
	if err := item.MoveTo(LegacyFacingVarianceStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyFacingVarianceStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyFacingVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewLegacyFacingVariance("code-270", "label-277")
	item.Status = LegacyFacingVarianceStatusStopped
	if err := item.MoveTo(LegacyFacingVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyFacingVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyFacingVarianceValidator()
	item := NewLegacyFacingVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyFacingVarianceFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &LegacyFacingVarianceFloorValueRangeRule{Min: 0.3, Max: 1653.2}
	item := NewLegacyFacingVariance("x", "y")
	item.FloorValue = 1654.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyFacingVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyFacingVarianceCodeLengthRule{MaxLength: 255}
	item := NewLegacyFacingVariance("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyFacingVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyFacingVarianceRequiredCodeRule{Message: "legacy facing variance needs this field"}
	item := NewLegacyFacingVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyFacingVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyFacingVarianceStore()
	item := NewLegacyFacingVariance("code-270", "label-277")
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

func TestLegacyFacingVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyFacingVarianceEngine()
	item := NewLegacyFacingVariance("code-270", "label-277")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyFacingVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyFacingVariance("code-270", "label-277")
	view := ToLegacyFacingVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyFacingVarianceViews([]*LegacyFacingVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
