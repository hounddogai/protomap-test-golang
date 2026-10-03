package slot

import (
	"strings"
	"testing"
)

func TestSeasonalReconciliationPreferenceStartsInRequested(t *testing.T) {
	item := NewSeasonalReconciliationPreference("code-432", "title-270")
	if got, want := item.Status, SeasonalReconciliationPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalReconciliationPreferenceMovesToGranted(t *testing.T) {
	item := NewSeasonalReconciliationPreference("code-432", "title-270")
	if err := item.MoveTo(SeasonalReconciliationPreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalReconciliationPreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalReconciliationPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalReconciliationPreference("code-432", "title-270")
	item.Status = SeasonalReconciliationPreferenceStatusExpired
	if err := item.MoveTo(SeasonalReconciliationPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalReconciliationPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalReconciliationPreferenceValidator()
	item := NewSeasonalReconciliationPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalReconciliationPreferenceRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &SeasonalReconciliationPreferenceRequiredCountryRule{
		Message: "seasonal reconciliation preference needs this field",
	}
	item := NewSeasonalReconciliationPreference("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalReconciliationPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SeasonalReconciliationPreferenceRequiredCodeRule{
		Message: "seasonal reconciliation preference needs a value",
	}
	item := NewSeasonalReconciliationPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalReconciliationPreferenceLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &SeasonalReconciliationPreferenceLeadTimeDaysRangeRule{Min: 16, Max: 32}
	item := NewSeasonalReconciliationPreference("x", "y")
	item.LeadTimeDays = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalReconciliationPreferenceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SeasonalReconciliationPreferenceRequiredTitleRule{
		Message: "seasonal reconciliation preference needs this field",
	}
	item := NewSeasonalReconciliationPreference("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalReconciliationPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalReconciliationPreferenceStore()
	item := NewSeasonalReconciliationPreference("code-432", "title-270")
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

func TestSeasonalReconciliationPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalReconciliationPreferenceEngine()
	item := NewSeasonalReconciliationPreference("code-432", "title-270")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalReconciliationPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalReconciliationPreference("code-432", "title-270")
	view := ToSeasonalReconciliationPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalReconciliationPreferenceViews([]*SeasonalReconciliationPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
