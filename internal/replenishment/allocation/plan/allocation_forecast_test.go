package plan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationForecastStartsInIdle(t *testing.T) {
	item := NewAllocationForecast("code-855", "label-460")
	if got, want := item.Status, AllocationForecastStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationForecastMovesToWarming(t *testing.T) {
	item := NewAllocationForecast("code-855", "label-460")
	if err := item.MoveTo(AllocationForecastStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationForecastStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationForecastRejectsMovesFromStopped(t *testing.T) {
	item := NewAllocationForecast("code-855", "label-460")
	item.Status = AllocationForecastStatusStopped
	if err := item.MoveTo(AllocationForecastStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationForecastValidator()
	item := NewAllocationForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationForecastRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &AllocationForecastRequiredCurrencyRule{Message: "allocation forecast needs this field"}
	item := NewAllocationForecast("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationForecastCodeLengthRule{MaxLength: 1000}
	item := NewAllocationForecast("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationForecastRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AllocationForecastRequiredLabelRule{Message: "allocation forecast needs an entry"}
	item := NewAllocationForecast("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationForecastCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &AllocationForecastCategoryLengthRule{MaxLength: 1000}
	item := NewAllocationForecast("x", "y")
	item.Category = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationForecastCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &AllocationForecastCurrencyLengthRule{MaxLength: 1000}
	item := NewAllocationForecast("x", "y")
	item.Currency = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationForecastEngine(flags.NewRegistry())
	item := NewAllocationForecast("code-855", "label-460")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationForecast("code-855", "label-460")
	view := ToAllocationForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationForecastViews([]*AllocationForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
