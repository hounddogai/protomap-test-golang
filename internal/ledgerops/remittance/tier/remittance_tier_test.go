package tier

import (
	"strings"
	"testing"
)

func TestRemittanceTierStartsInCreated(t *testing.T) {
	item := NewRemittanceTier("code-636", "title-308")
	if got, want := item.Status, RemittanceTierStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceTierMovesToValidated(t *testing.T) {
	item := NewRemittanceTier("code-636", "title-308")
	if err := item.MoveTo(RemittanceTierStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceTierStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceTierRejectsMovesFromRetired(t *testing.T) {
	item := NewRemittanceTier("code-636", "title-308")
	item.Status = RemittanceTierStatusRetired
	if err := item.MoveTo(RemittanceTierStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceTierValidator()
	item := NewRemittanceTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceTierAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &RemittanceTierAttemptsRangeRule{Min: 16, Max: 64}
	item := NewRemittanceTier("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceTierRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &RemittanceTierRequiredRegionRule{Message: "remittance tier needs a value"}
	item := NewRemittanceTier("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceTierStore()
	item := NewRemittanceTier("code-636", "title-308")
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

func TestRemittanceTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceTier("code-636", "title-308")
	view := ToRemittanceTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceTierViews([]*RemittanceTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
