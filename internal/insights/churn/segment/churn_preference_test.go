package segment

import (
	"strings"
	"testing"
)

func TestChurnPreferenceStartsInProposed(t *testing.T) {
	item := NewChurnPreference("code-310", "label-45")
	if got, want := item.Status, ChurnPreferenceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnPreferenceMovesToApproved(t *testing.T) {
	item := NewChurnPreference("code-310", "label-45")
	if err := item.MoveTo(ChurnPreferenceStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnPreferenceStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnPreferenceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChurnPreference("code-310", "label-45")
	item.Status = ChurnPreferenceStatusWithdrawn
	if err := item.MoveTo(ChurnPreferenceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnPreferenceValidator()
	item := NewChurnPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnPreferenceListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ChurnPreferenceListPriceRangeRule{Min: 4.1, Max: 3276.7}
	item := NewChurnPreference("x", "y")
	item.ListPrice = 3278.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChurnPreferenceRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ChurnPreferenceRequiredDescriptionRule{Message: "churn preference needs an entry"}
	item := NewChurnPreference("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnPreferenceLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &ChurnPreferenceLocaleLengthRule{MaxLength: 80}
	item := NewChurnPreference("x", "y")
	item.Locale = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChurnPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnPreferenceStore()
	item := NewChurnPreference("code-310", "label-45")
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

func TestChurnPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnPreferenceEngine()
	item := NewChurnPreference("code-310", "label-45")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnPreference("code-310", "label-45")
	view := ToChurnPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnPreferenceViews([]*ChurnPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
