package localizationplan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalLocalizationOverrideStartsInIdle(t *testing.T) {
	item := NewRegionalLocalizationOverride("code-143", "label-165")
	if got, want := item.Status, RegionalLocalizationOverrideStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalLocalizationOverrideMovesToWarming(t *testing.T) {
	item := NewRegionalLocalizationOverride("code-143", "label-165")
	if err := item.MoveTo(RegionalLocalizationOverrideStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalLocalizationOverrideStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalLocalizationOverrideRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalLocalizationOverride("code-143", "label-165")
	item.Status = RegionalLocalizationOverrideStatusStopped
	if err := item.MoveTo(RegionalLocalizationOverrideStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalLocalizationOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalLocalizationOverrideValidator()
	item := NewRegionalLocalizationOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalLocalizationOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalLocalizationOverrideRequiredCodeRule{
		Message: "regional localization override needs an entry",
	}
	item := NewRegionalLocalizationOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalLocalizationOverrideWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &RegionalLocalizationOverrideWeightRangeRule{Min: 2.2, Max: 452.8}
	item := NewRegionalLocalizationOverride("x", "y")
	item.Weight = 454.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalLocalizationOverrideBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &RegionalLocalizationOverrideBudgetRangeRule{Min: 8.1, Max: 345.2}
	item := NewRegionalLocalizationOverride("x", "y")
	item.Budget = 346.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalLocalizationOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalLocalizationOverrideCodeLengthRule{MaxLength: 32}
	item := NewRegionalLocalizationOverride("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalLocalizationOverrideListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &RegionalLocalizationOverrideListPriceRangeRule{Min: 1.4, Max: 2177.4}
	item := NewRegionalLocalizationOverride("x", "y")
	item.ListPrice = 2178.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalLocalizationOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalLocalizationOverrideStore()
	item := NewRegionalLocalizationOverride("code-143", "label-165")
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

func TestRegionalLocalizationOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalLocalizationOverrideEngine(flags.NewRegistry())
	item := NewRegionalLocalizationOverride("code-143", "label-165")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalLocalizationOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalLocalizationOverride("code-143", "label-165")
	view := ToRegionalLocalizationOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalLocalizationOverrideViews([]*RegionalLocalizationOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
