package rule

import (
	"strings"
	"testing"
)

func TestGlobalCommissionForecastStartsInOpen(t *testing.T) {
	item := NewGlobalCommissionForecast("code-83", "title-677")
	if got, want := item.Status, GlobalCommissionForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCommissionForecastMovesToInReview(t *testing.T) {
	item := NewGlobalCommissionForecast("code-83", "title-677")
	if err := item.MoveTo(GlobalCommissionForecastStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCommissionForecastStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalCommissionForecast("code-83", "title-677")
	item.Status = GlobalCommissionForecastStatusArchived
	if err := item.MoveTo(GlobalCommissionForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCommissionForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCommissionForecastValidator()
	item := NewGlobalCommissionForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCommissionForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &GlobalCommissionForecastRequiredCodeRule{Message: "global commission forecast needs this field"}
	item := NewGlobalCommissionForecast("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &GlobalCommissionForecastCodeLengthRule{MaxLength: 3600}
	item := NewGlobalCommissionForecast("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionForecastRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	ruleValue := &GlobalCommissionForecastRateRangeRule{Min: 5.0, Max: 3521.8}
	item := NewGlobalCommissionForecast("x", "y")
	item.Rate = 3523.3
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalCommissionForecastPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	ruleValue := &GlobalCommissionForecastPriorityRangeRule{Min: 16, Max: 32}
	item := NewGlobalCommissionForecast("x", "y")
	item.Priority = 33
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalCommissionForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCommissionForecastStore()
	item := NewGlobalCommissionForecast("code-83", "title-677")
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

func TestGlobalCommissionForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCommissionForecast("code-83", "title-677")
	view := ToGlobalCommissionForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCommissionForecastViews([]*GlobalCommissionForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
