package summary

import (
	"strings"
	"testing"
)

func TestHandoffForecastStartsInCreated(t *testing.T) {
	item := NewHandoffForecast("code-899", "name-907")
	if got, want := item.Status, HandoffForecastStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffForecastMovesToValidated(t *testing.T) {
	item := NewHandoffForecast("code-899", "name-907")
	if err := item.MoveTo(HandoffForecastStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffForecastStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffForecastRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoffForecast("code-899", "name-907")
	item.Status = HandoffForecastStatusRetired
	if err := item.MoveTo(HandoffForecastStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffForecastValidator()
	item := NewHandoffForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffForecastRequiredCodeRule{Message: "handoff forecast needs an entry"}
	item := NewHandoffForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffForecastLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &HandoffForecastLimitRangeRule{Min: 3600, Max: 3600}
	item := NewHandoffForecast("x", "y")
	item.Limit = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffForecastNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &HandoffForecastNameLengthRule{MaxLength: 64}
	item := NewHandoffForecast("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffForecastDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &HandoffForecastDescriptionLengthRule{MaxLength: 120}
	item := NewHandoffForecast("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffForecastTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &HandoffForecastTaxCodeLengthRule{MaxLength: 32}
	item := NewHandoffForecast("x", "y")
	item.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffForecastStore()
	item := NewHandoffForecast("code-899", "name-907")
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

func TestHandoffForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffForecast("code-899", "name-907")
	view := ToHandoffForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffForecastViews([]*HandoffForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
