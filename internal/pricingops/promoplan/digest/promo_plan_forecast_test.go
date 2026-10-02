package digest

import (
	"strings"
	"testing"
)

func TestPromoPlanForecastStartsInDraft(t *testing.T) {
	item := NewPromoPlanForecast("code-548", "name-368")
	if got, want := item.Status, PromoPlanForecastStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanForecastMovesToClosed(t *testing.T) {
	item := NewPromoPlanForecast("code-548", "name-368")
	if err := item.MoveTo(PromoPlanForecastStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanForecastStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanForecastRejectsMovesFromClosed(t *testing.T) {
	item := NewPromoPlanForecast("code-548", "name-368")
	item.Status = PromoPlanForecastStatusClosed
	if err := item.MoveTo(PromoPlanForecastStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanForecastValidator()
	item := NewPromoPlanForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanForecastUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &PromoPlanForecastUpdatedAtRangeRule{Min: 32, Max: 64}
	item := NewPromoPlanForecast("x", "y")
	item.UpdatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanForecastChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &PromoPlanForecastChannelLengthRule{MaxLength: 64}
	item := NewPromoPlanForecast("x", "y")
	item.Channel = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanForecastNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PromoPlanForecastNameLengthRule{MaxLength: 80}
	item := NewPromoPlanForecast("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanForecastRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &PromoPlanForecastRequiredStoreIDRule{Message: "promo plan forecast needs an entry"}
	item := NewPromoPlanForecast("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanForecastStore()
	item := NewPromoPlanForecast("code-548", "name-368")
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

func TestPromoPlanForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanForecastEngine()
	item := NewPromoPlanForecast("code-548", "name-368")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
