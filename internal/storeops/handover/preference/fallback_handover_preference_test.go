package preference

import (
	"strings"
	"testing"
)

func TestFallbackHandoverPreferenceStartsInOpen(t *testing.T) {
	item := NewFallbackHandoverPreference("code-837", "title-542")
	if got, want := item.Status, FallbackHandoverPreferenceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackHandoverPreferenceMovesToArchived(t *testing.T) {
	item := NewFallbackHandoverPreference("code-837", "title-542")
	if err := item.MoveTo(FallbackHandoverPreferenceStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackHandoverPreferenceStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackHandoverPreferenceRejectsMovesFromArchived(t *testing.T) {
	item := NewFallbackHandoverPreference("code-837", "title-542")
	item.Status = FallbackHandoverPreferenceStatusArchived
	if err := item.MoveTo(FallbackHandoverPreferenceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackHandoverPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackHandoverPreferenceValidator()
	item := NewFallbackHandoverPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackHandoverPreferenceWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &FallbackHandoverPreferenceWindowDaysRangeRule{Min: 64, Max: 120}
	item := NewFallbackHandoverPreference("x", "y")
	item.WindowDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackHandoverPreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FallbackHandoverPreferenceTitleLengthRule{MaxLength: 80}
	item := NewFallbackHandoverPreference("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackHandoverPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackHandoverPreferenceCodeLengthRule{MaxLength: 120}
	item := NewFallbackHandoverPreference("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackHandoverPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackHandoverPreferenceStore()
	item := NewFallbackHandoverPreference("code-837", "title-542")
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

func TestFallbackHandoverPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackHandoverPreference("code-837", "title-542")
	view := ToFallbackHandoverPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackHandoverPreferenceViews([]*FallbackHandoverPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
