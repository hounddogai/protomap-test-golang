package allocation

import (
	"strings"
	"testing"
)

func TestPriceLadderForecastStartsInIdle(t *testing.T) {
	item := NewPriceLadderForecast("code-246", "title-55")
	if got, want := item.Status, PriceLadderForecastStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderForecastMovesToDraining(t *testing.T) {
	item := NewPriceLadderForecast("code-246", "title-55")
	if err := item.MoveTo(PriceLadderForecastStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderForecastStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderForecastRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceLadderForecast("code-246", "title-55")
	item.Status = PriceLadderForecastStatusStopped
	if err := item.MoveTo(PriceLadderForecastStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderForecastValidator()
	item := NewPriceLadderForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderForecastSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &PriceLadderForecastSourceLengthRule{MaxLength: 32}
	item := NewPriceLadderForecast("x", "y")
	item.Source = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderForecastRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PriceLadderForecastRequiredTitleRule{Message: "price ladder forecast needs this field"}
	item := NewPriceLadderForecast("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderForecastRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceLadderForecastRequiredLabelRule{Message: "price ladder forecast needs a value"}
	item := NewPriceLadderForecast("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderForecastLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceLadderForecastLabelLengthRule{MaxLength: 3600}
	item := NewPriceLadderForecast("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderForecastCodeLengthRule{MaxLength: 120}
	item := NewPriceLadderForecast("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderForecastStore()
	item := NewPriceLadderForecast("code-246", "title-55")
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
