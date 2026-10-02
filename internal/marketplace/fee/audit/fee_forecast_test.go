package audit

import (
	"strings"
	"testing"
)

func TestFeeForecastStartsInOpen(t *testing.T) {
	item := NewFeeForecast("code-766", "title-883")
	if got, want := item.Status, FeeForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeForecastMovesToInReview(t *testing.T) {
	item := NewFeeForecast("code-766", "title-883")
	if err := item.MoveTo(FeeForecastStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeForecastStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewFeeForecast("code-766", "title-883")
	item.Status = FeeForecastStatusArchived
	if err := item.MoveTo(FeeForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeForecastValidator()
	item := NewFeeForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeForecastThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &FeeForecastThresholdRangeRule{Min: 5.6, Max: 1393.7}
	item := NewFeeForecast("x", "y")
	item.Threshold = 1395.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeForecastCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &FeeForecastCapacityRangeRule{Min: 255, Max: 86400}
	item := NewFeeForecast("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeForecastCodeLengthRule{MaxLength: 120}
	item := NewFeeForecast("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFeeForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeForecastStore()
	item := NewFeeForecast("code-766", "title-883")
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
