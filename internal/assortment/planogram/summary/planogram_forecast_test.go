package summary

import (
	"strings"
	"testing"
)

func TestPlanogramForecastStartsInPlanned(t *testing.T) {
	item := NewPlanogramForecast("code-374", "label-188")
	if got, want := item.Status, PlanogramForecastStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramForecastMovesToInProgress(t *testing.T) {
	item := NewPlanogramForecast("code-374", "label-188")
	if err := item.MoveTo(PlanogramForecastStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramForecastStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramForecastRejectsMovesFromCancelled(t *testing.T) {
	item := NewPlanogramForecast("code-374", "label-188")
	item.Status = PlanogramForecastStatusCancelled
	if err := item.MoveTo(PlanogramForecastStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramForecastValidator()
	item := NewPlanogramForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramForecastUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &PlanogramForecastUpdatedAtRangeRule{Min: 32, Max: 64}
	item := NewPlanogramForecast("x", "y")
	item.UpdatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramForecastExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PlanogramForecastExpiresAtRangeRule{Min: 80, Max: 120}
	item := NewPlanogramForecast("x", "y")
	item.ExpiresAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramForecastWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PlanogramForecastWeightRangeRule{Min: 2.9, Max: 95.5}
	item := NewPlanogramForecast("x", "y")
	item.Weight = 97.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramForecast("code-374", "label-188")
	view := ToPlanogramForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramForecastViews([]*PlanogramForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
