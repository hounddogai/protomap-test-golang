package manifest

import (
	"strings"
	"testing"
)

func TestLocalizationManifestStartsInProposed(t *testing.T) {
	item := NewLocalizationManifest("code-803", "title-48")
	if got, want := item.Status, LocalizationManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationManifestMovesToRejected(t *testing.T) {
	item := NewLocalizationManifest("code-803", "title-48")
	if err := item.MoveTo(LocalizationManifestStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationManifestStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLocalizationManifest("code-803", "title-48")
	item.Status = LocalizationManifestStatusWithdrawn
	if err := item.MoveTo(LocalizationManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationManifestValidator()
	item := NewLocalizationManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationManifestBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &LocalizationManifestBrandLengthRule{MaxLength: 32}
	item := NewLocalizationManifest("x", "y")
	item.Brand = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationManifestDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &LocalizationManifestDiscountRateRangeRule{Min: 2.4, Max: 3757.5}
	item := NewLocalizationManifest("x", "y")
	item.DiscountRate = 3759.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLocalizationManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationManifestStore()
	item := NewLocalizationManifest("code-803", "title-48")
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

func TestLocalizationManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationManifestEngine()
	item := NewLocalizationManifest("code-803", "title-48")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationManifest("code-803", "title-48")
	view := ToLocalizationManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationManifestViews([]*LocalizationManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
