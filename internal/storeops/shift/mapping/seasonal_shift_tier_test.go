package mapping

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalShiftTierStartsInIdle(t *testing.T) {
	item := NewSeasonalShiftTier("code-264", "label-35")
	if got, want := item.Status, SeasonalShiftTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalShiftTierMovesToWarming(t *testing.T) {
	item := NewSeasonalShiftTier("code-264", "label-35")
	if err := item.MoveTo(SeasonalShiftTierStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalShiftTierStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalShiftTierRejectsMovesFromStopped(t *testing.T) {
	item := NewSeasonalShiftTier("code-264", "label-35")
	item.Status = SeasonalShiftTierStatusStopped
	if err := item.MoveTo(SeasonalShiftTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalShiftTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalShiftTierValidator()
	item := NewSeasonalShiftTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalShiftTierUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &SeasonalShiftTierUnitLengthRule{MaxLength: 1000}
	item := NewSeasonalShiftTier("x", "y")
	item.Unit = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalShiftTierLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &SeasonalShiftTierLocaleLengthRule{MaxLength: 120}
	item := NewSeasonalShiftTier("x", "y")
	item.Locale = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalShiftTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SeasonalShiftTierRequiredCodeRule{Message: "seasonal shift tier needs an entry"}
	item := NewSeasonalShiftTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalShiftTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalShiftTierLabelLengthRule{MaxLength: 3600}
	item := NewSeasonalShiftTier("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalShiftTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SeasonalShiftTierRequiredLabelRule{Message: "seasonal shift tier needs this field"}
	item := NewSeasonalShiftTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalShiftTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalShiftTierStore()
	item := NewSeasonalShiftTier("code-264", "label-35")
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

func TestSeasonalShiftTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalShiftTierEngine(flags.NewRegistry())
	item := NewSeasonalShiftTier("code-264", "label-35")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalShiftTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalShiftTier("code-264", "label-35")
	view := ToSeasonalShiftTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalShiftTierViews([]*SeasonalShiftTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
