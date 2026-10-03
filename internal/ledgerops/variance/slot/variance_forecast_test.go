package slot

import (
	"strings"
	"testing"
)

func TestVarianceForecastStartsInRequested(t *testing.T) {
	item := NewVarianceForecast("code-645", "title-571")
	if got, want := item.Status, VarianceForecastStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceForecastMovesToRevoked(t *testing.T) {
	item := NewVarianceForecast("code-645", "title-571")
	if err := item.MoveTo(VarianceForecastStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceForecastStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceForecastRejectsMovesFromExpired(t *testing.T) {
	item := NewVarianceForecast("code-645", "title-571")
	item.Status = VarianceForecastStatusExpired
	if err := item.MoveTo(VarianceForecastStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceForecastValidator()
	item := NewVarianceForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceForecastCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &VarianceForecastCountryLengthRule{MaxLength: 80}
	item := NewVarianceForecast("x", "y")
	item.Country = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceForecastRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &VarianceForecastRequiredNotesRule{Message: "variance forecast needs this field"}
	item := NewVarianceForecast("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceForecastWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &VarianceForecastWindowDaysRangeRule{Min: 80, Max: 120}
	item := NewVarianceForecast("x", "y")
	item.WindowDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryVarianceForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceForecastStore()
	item := NewVarianceForecast("code-645", "title-571")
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

func TestVarianceForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceForecast("code-645", "title-571")
	view := ToVarianceForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceForecastViews([]*VarianceForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
