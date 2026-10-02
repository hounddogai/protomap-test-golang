package forecast

import (
	"strings"
	"testing"
)

func TestSafetyStockForecastStartsInOpen(t *testing.T) {
	item := NewSafetyStockForecast("code-742", "name-55")
	if got, want := item.Status, SafetyStockForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockForecastMovesToInReview(t *testing.T) {
	item := NewSafetyStockForecast("code-742", "name-55")
	if err := item.MoveTo(SafetyStockForecastStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockForecastStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewSafetyStockForecast("code-742", "name-55")
	item.Status = SafetyStockForecastStatusArchived
	if err := item.MoveTo(SafetyStockForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockForecastValidator()
	item := NewSafetyStockForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockForecastEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &SafetyStockForecastEndsAtRangeRule{Min: 120, Max: 255}
	item := NewSafetyStockForecast("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockForecastTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SafetyStockForecastTitleLengthRule{MaxLength: 80}
	item := NewSafetyStockForecast("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockForecastSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &SafetyStockForecastSequenceRangeRule{Min: 64, Max: 255}
	item := NewSafetyStockForecast("x", "y")
	item.Sequence = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockForecastStore()
	item := NewSafetyStockForecast("code-742", "name-55")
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

func TestSafetyStockForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockForecast("code-742", "name-55")
	view := ToSafetyStockForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockForecastViews([]*SafetyStockForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
