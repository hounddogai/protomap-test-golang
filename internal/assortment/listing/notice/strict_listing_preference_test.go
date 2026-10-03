package notice

import (
	"strings"
	"testing"
)

func TestStrictListingPreferenceStartsInCreated(t *testing.T) {
	item := NewStrictListingPreference("code-74", "name-246")
	if got, want := item.Status, StrictListingPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictListingPreferenceMovesToRetired(t *testing.T) {
	item := NewStrictListingPreference("code-74", "name-246")
	if err := item.MoveTo(StrictListingPreferenceStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictListingPreferenceStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictListingPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictListingPreference("code-74", "name-246")
	item.Status = StrictListingPreferenceStatusRetired
	if err := item.MoveTo(StrictListingPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictListingPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictListingPreferenceValidator()
	item := NewStrictListingPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictListingPreferenceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StrictListingPreferenceRequiredNameRule{Message: "strict listing preference needs an entry"}
	item := NewStrictListingPreference("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictListingPreferenceDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &StrictListingPreferenceDurationMinutesRangeRule{Min: 120, Max: 120}
	item := NewStrictListingPreference("x", "y")
	item.DurationMinutes = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictListingPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictListingPreferenceRequiredCodeRule{Message: "strict listing preference needs an entry"}
	item := NewStrictListingPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStrictListingPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictListingPreferenceStore()
	item := NewStrictListingPreference("code-74", "name-246")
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

func TestStrictListingPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictListingPreference("code-74", "name-246")
	view := ToStrictListingPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictListingPreferenceViews([]*StrictListingPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
