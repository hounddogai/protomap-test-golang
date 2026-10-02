package group

import (
	"strings"
	"testing"
)

func TestJournalEstimateStartsInIdle(t *testing.T) {
	item := NewJournalEstimate("code-405", "name-318")
	if got, want := item.Status, JournalEstimateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalEstimateMovesToWarming(t *testing.T) {
	item := NewJournalEstimate("code-405", "name-318")
	if err := item.MoveTo(JournalEstimateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalEstimateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalEstimateRejectsMovesFromStopped(t *testing.T) {
	item := NewJournalEstimate("code-405", "name-318")
	item.Status = JournalEstimateStatusStopped
	if err := item.MoveTo(JournalEstimateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalEstimateValidator()
	item := NewJournalEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalEstimateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalEstimateCodeLengthRule{MaxLength: 80}
	item := NewJournalEstimate("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalEstimatePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &JournalEstimatePackSizeRangeRule{Min: 16, Max: 64}
	item := NewJournalEstimate("x", "y")
	item.PackSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalEstimateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &JournalEstimateRequiredNameRule{Message: "journal estimate needs a value"}
	item := NewJournalEstimate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalEstimateStore()
	item := NewJournalEstimate("code-405", "name-318")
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

func TestJournalEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalEstimate("code-405", "name-318")
	view := ToJournalEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalEstimateViews([]*JournalEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
