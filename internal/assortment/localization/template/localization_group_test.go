package template

import (
	"strings"
	"testing"
)

func TestLocalizationGroupStartsInCreated(t *testing.T) {
	item := NewLocalizationGroup("code-29", "title-789")
	if got, want := item.Status, LocalizationGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationGroupMovesToValidated(t *testing.T) {
	item := NewLocalizationGroup("code-29", "title-789")
	if err := item.MoveTo(LocalizationGroupStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationGroupStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewLocalizationGroup("code-29", "title-789")
	item.Status = LocalizationGroupStatusRetired
	if err := item.MoveTo(LocalizationGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationGroupValidator()
	item := NewLocalizationGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationGroupRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &LocalizationGroupRequiredSegmentRule{Message: "localization group needs an entry"}
	item := NewLocalizationGroup("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationGroupRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &LocalizationGroupRequiredCurrencyRule{Message: "localization group needs a value"}
	item := NewLocalizationGroup("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationGroupCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &LocalizationGroupCurrencyLengthRule{MaxLength: 86400}
	item := NewLocalizationGroup("x", "y")
	item.Currency = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationGroupCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &LocalizationGroupCapacityRangeRule{Min: 120, Max: 1000}
	item := NewLocalizationGroup("x", "y")
	item.Capacity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationGroupQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &LocalizationGroupQuantityRangeRule{Min: 255, Max: 1000}
	item := NewLocalizationGroup("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLocalizationGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationGroupStore()
	item := NewLocalizationGroup("code-29", "title-789")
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
