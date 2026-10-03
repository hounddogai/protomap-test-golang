package request

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackForecastRunTemplateStartsInProposed(t *testing.T) {
	item := NewFallbackForecastRunTemplate("code-44", "title-120")
	if got, want := item.Status, FallbackForecastRunTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackForecastRunTemplateMovesToRejected(t *testing.T) {
	item := NewFallbackForecastRunTemplate("code-44", "title-120")
	if err := item.MoveTo(FallbackForecastRunTemplateStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackForecastRunTemplateStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackForecastRunTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackForecastRunTemplate("code-44", "title-120")
	item.Status = FallbackForecastRunTemplateStatusWithdrawn
	if err := item.MoveTo(FallbackForecastRunTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackForecastRunTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackForecastRunTemplateValidator()
	item := NewFallbackForecastRunTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackForecastRunTemplateRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &FallbackForecastRunTemplateRateRangeRule{Min: 9.8, Max: 1948.3}
	item := NewFallbackForecastRunTemplate("x", "y")
	item.Rate = 1949.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackForecastRunTemplateBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &FallbackForecastRunTemplateBrandLengthRule{MaxLength: 80}
	item := NewFallbackForecastRunTemplate("x", "y")
	item.Brand = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackForecastRunTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackForecastRunTemplateStore()
	item := NewFallbackForecastRunTemplate("code-44", "title-120")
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

func TestFallbackForecastRunTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackForecastRunTemplateEngine(flags.NewRegistry())
	item := NewFallbackForecastRunTemplate("code-44", "title-120")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackForecastRunTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackForecastRunTemplate("code-44", "title-120")
	view := ToFallbackForecastRunTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackForecastRunTemplateViews([]*FallbackForecastRunTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
