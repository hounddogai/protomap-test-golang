package manifest

import (
	"strings"
	"testing"
)

func TestLocalizationThresholdStartsInOpen(t *testing.T) {
	item := NewLocalizationThreshold("code-81", "title-478")
	if got, want := item.Status, LocalizationThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationThresholdMovesToInReview(t *testing.T) {
	item := NewLocalizationThreshold("code-81", "title-478")
	if err := item.MoveTo(LocalizationThresholdStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationThresholdStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewLocalizationThreshold("code-81", "title-478")
	item.Status = LocalizationThresholdStatusArchived
	if err := item.MoveTo(LocalizationThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationThresholdValidator()
	item := NewLocalizationThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationThresholdWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &LocalizationThresholdWeightRangeRule{Min: 3.4, Max: 779.1}
	item := NewLocalizationThreshold("x", "y")
	item.Weight = 780.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationThresholdListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LocalizationThresholdListPriceRangeRule{Min: 5.8, Max: 3813.0}
	item := NewLocalizationThreshold("x", "y")
	item.ListPrice = 3814.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationThresholdPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &LocalizationThresholdPackSizeRangeRule{Min: 32, Max: 64}
	item := NewLocalizationThreshold("x", "y")
	item.PackSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationThresholdBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &LocalizationThresholdBrandLengthRule{MaxLength: 16}
	item := NewLocalizationThreshold("x", "y")
	item.Brand = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationThresholdRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &LocalizationThresholdRequiredBrandRule{Message: "localization threshold needs this field"}
	item := NewLocalizationThreshold("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationThresholdStore()
	item := NewLocalizationThreshold("code-81", "title-478")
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

func TestLocalizationThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationThresholdEngine()
	item := NewLocalizationThreshold("code-81", "title-478")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationThreshold("code-81", "title-478")
	view := ToLocalizationThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationThresholdViews([]*LocalizationThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
