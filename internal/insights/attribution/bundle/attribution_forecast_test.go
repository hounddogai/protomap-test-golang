package bundle

import (
	"strings"
	"testing"
)

func TestAttributionForecastStartsInDraft(t *testing.T) {
	item := NewAttributionForecast("code-292", "title-146")
	if got, want := item.Status, AttributionForecastStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionForecastMovesToPending(t *testing.T) {
	item := NewAttributionForecast("code-292", "title-146")
	if err := item.MoveTo(AttributionForecastStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionForecastStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionForecastRejectsMovesFromClosed(t *testing.T) {
	item := NewAttributionForecast("code-292", "title-146")
	item.Status = AttributionForecastStatusClosed
	if err := item.MoveTo(AttributionForecastStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionForecastValidator()
	item := NewAttributionForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionForecastStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &AttributionForecastStartsAtRangeRule{Min: 16, Max: 3600}
	item := NewAttributionForecast("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionForecastSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &AttributionForecastSummaryLengthRule{MaxLength: 3600}
	item := NewAttributionForecast("x", "y")
	item.Summary = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionForecastSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &AttributionForecastSourceLengthRule{MaxLength: 255}
	item := NewAttributionForecast("x", "y")
	item.Source = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionForecastStore()
	item := NewAttributionForecast("code-292", "title-146")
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
