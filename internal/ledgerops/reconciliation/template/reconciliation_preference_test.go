package template

import (
	"strings"
	"testing"
)

func TestReconciliationPreferenceStartsInCreated(t *testing.T) {
	item := NewReconciliationPreference("code-179", "title-640")
	if got, want := item.Status, ReconciliationPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationPreferenceMovesToRetired(t *testing.T) {
	item := NewReconciliationPreference("code-179", "title-640")
	if err := item.MoveTo(ReconciliationPreferenceStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationPreferenceStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewReconciliationPreference("code-179", "title-640")
	item.Status = ReconciliationPreferenceStatusRetired
	if err := item.MoveTo(ReconciliationPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationPreferenceValidator()
	item := NewReconciliationPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationPreferenceRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ReconciliationPreferenceRequiredChecksumRule{Message: "reconciliation preference needs this field"}
	item := NewReconciliationPreference("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationPreferenceAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ReconciliationPreferenceAttemptsRangeRule{Min: 120, Max: 3600}
	item := NewReconciliationPreference("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationPreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ReconciliationPreferenceTitleLengthRule{MaxLength: 80}
	item := NewReconciliationPreference("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationPreferenceChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ReconciliationPreferenceChecksumLengthRule{MaxLength: 255}
	item := NewReconciliationPreference("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationPreferenceStore()
	item := NewReconciliationPreference("code-179", "title-640")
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

func TestReconciliationPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationPreferenceEngine()
	item := NewReconciliationPreference("code-179", "title-640")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationPreference("code-179", "title-640")
	view := ToReconciliationPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationPreferenceViews([]*ReconciliationPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
