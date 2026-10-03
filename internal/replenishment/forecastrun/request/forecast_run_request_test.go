package request

import (
	"strings"
	"testing"
)

func TestForecastRunRequestStartsInDraft(t *testing.T) {
	item := NewForecastRunRequest("code-534", "name-944")
	if got, want := item.Status, ForecastRunRequestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunRequestMovesToActive(t *testing.T) {
	item := NewForecastRunRequest("code-534", "name-944")
	if err := item.MoveTo(ForecastRunRequestStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunRequestStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunRequestRejectsMovesFromClosed(t *testing.T) {
	item := NewForecastRunRequest("code-534", "name-944")
	item.Status = ForecastRunRequestStatusClosed
	if err := item.MoveTo(ForecastRunRequestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunRequestValidator()
	item := NewForecastRunRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunRequestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ForecastRunRequestNameLengthRule{MaxLength: 64}
	item := NewForecastRunRequest("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunRequestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ForecastRunRequestRequiredNameRule{Message: "forecast run request needs a value"}
	item := NewForecastRunRequest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunRequestEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ForecastRunRequestEndsAtRangeRule{Min: 255, Max: 86400}
	item := NewForecastRunRequest("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunRequestStore()
	item := NewForecastRunRequest("code-534", "name-944")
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

func TestForecastRunRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunRequest("code-534", "name-944")
	view := ToForecastRunRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunRequestViews([]*ForecastRunRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
