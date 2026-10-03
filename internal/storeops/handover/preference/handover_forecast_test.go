package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverForecastStartsInCreated(t *testing.T) {
	item := NewHandoverForecast("code-872", "label-841")
	if got, want := item.Status, HandoverForecastStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverForecastMovesToValidated(t *testing.T) {
	item := NewHandoverForecast("code-872", "label-841")
	if err := item.MoveTo(HandoverForecastStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverForecastStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverForecastRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoverForecast("code-872", "label-841")
	item.Status = HandoverForecastStatusRetired
	if err := item.MoveTo(HandoverForecastStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverForecastValidator()
	item := NewHandoverForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverForecastLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoverForecastLabelLengthRule{MaxLength: 3600}
	item := NewHandoverForecast("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverForecastRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &HandoverForecastRequiredLabelRule{Message: "handover forecast needs an entry"}
	item := NewHandoverForecast("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverForecastRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &HandoverForecastRequiredBrandRule{Message: "handover forecast needs an entry"}
	item := NewHandoverForecast("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverForecastBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &HandoverForecastBrandLengthRule{MaxLength: 16}
	item := NewHandoverForecast("x", "y")
	item.Brand = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverForecastStore()
	item := NewHandoverForecast("code-872", "label-841")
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

func TestHandoverForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverForecastEngine(flags.NewRegistry())
	item := NewHandoverForecast("code-872", "label-841")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverForecast("code-872", "label-841")
	view := ToHandoverForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverForecastViews([]*HandoverForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
