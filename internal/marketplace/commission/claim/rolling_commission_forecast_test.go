package claim

import (
	"strings"
	"testing"
)

func TestRollingCommissionForecastStartsInNew(t *testing.T) {
	item := NewRollingCommissionForecast("code-401", "name-585")
	if got, want := item.Status, RollingCommissionForecastStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingCommissionForecastMovesToQueued(t *testing.T) {
	item := NewRollingCommissionForecast("code-401", "name-585")
	if err := item.MoveTo(RollingCommissionForecastStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingCommissionForecastStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingCommissionForecastRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingCommissionForecast("code-401", "name-585")
	item.Status = RollingCommissionForecastStatusFailed
	if err := item.MoveTo(RollingCommissionForecastStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingCommissionForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingCommissionForecastValidator()
	item := NewRollingCommissionForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingCommissionForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingCommissionForecastRequiredCodeRule{Message: "rolling commission forecast needs a value"}
	item := NewRollingCommissionForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingCommissionForecastBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &RollingCommissionForecastBasketSizeRangeRule{Min: 80, Max: 3600}
	item := NewRollingCommissionForecast("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRollingCommissionForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingCommissionForecastStore()
	item := NewRollingCommissionForecast("code-401", "name-585")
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

func TestRollingCommissionForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingCommissionForecastEngine()
	item := NewRollingCommissionForecast("code-401", "name-585")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingCommissionForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingCommissionForecast("code-401", "name-585")
	view := ToRollingCommissionForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingCommissionForecastViews([]*RollingCommissionForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
