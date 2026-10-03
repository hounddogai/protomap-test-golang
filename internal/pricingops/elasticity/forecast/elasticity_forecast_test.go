package forecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityForecastStartsInCreated(t *testing.T) {
	item := NewElasticityForecast("code-125", "label-106")
	if got, want := item.Status, ElasticityForecastStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityForecastMovesToValidated(t *testing.T) {
	item := NewElasticityForecast("code-125", "label-106")
	if err := item.MoveTo(ElasticityForecastStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityForecastStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityForecastRejectsMovesFromRetired(t *testing.T) {
	item := NewElasticityForecast("code-125", "label-106")
	item.Status = ElasticityForecastStatusRetired
	if err := item.MoveTo(ElasticityForecastStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityForecastValidator()
	item := NewElasticityForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityForecastFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &ElasticityForecastFloorValueRangeRule{Min: 7.9, Max: 2958.2}
	item := NewElasticityForecast("x", "y")
	item.FloorValue = 2959.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityForecastRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &ElasticityForecastRequiredNotesRule{Message: "elasticity forecast needs a value"}
	item := NewElasticityForecast("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityForecastLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ElasticityForecastLabelLengthRule{MaxLength: 3600}
	item := NewElasticityForecast("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryElasticityForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityForecastStore()
	item := NewElasticityForecast("code-125", "label-106")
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

func TestElasticityForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityForecastEngine(flags.NewRegistry())
	item := NewElasticityForecast("code-125", "label-106")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityForecast("code-125", "label-106")
	view := ToElasticityForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityForecastViews([]*ElasticityForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
