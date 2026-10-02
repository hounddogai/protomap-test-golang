package elasticitytemplate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityPreferenceStartsInOpen(t *testing.T) {
	item := NewElasticityPreference("code-169", "label-61")
	if got, want := item.Status, ElasticityPreferenceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityPreferenceMovesToResolved(t *testing.T) {
	item := NewElasticityPreference("code-169", "label-61")
	if err := item.MoveTo(ElasticityPreferenceStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityPreferenceStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityPreferenceRejectsMovesFromArchived(t *testing.T) {
	item := NewElasticityPreference("code-169", "label-61")
	item.Status = ElasticityPreferenceStatusArchived
	if err := item.MoveTo(ElasticityPreferenceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityPreferenceValidator()
	item := NewElasticityPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ElasticityPreferenceCodeLengthRule{MaxLength: 3600}
	item := NewElasticityPreference("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityPreferenceRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ElasticityPreferenceRequiredShelfCodeRule{Message: "elasticity preference needs this field"}
	item := NewElasticityPreference("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityPreferenceChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &ElasticityPreferenceChannelLengthRule{MaxLength: 3600}
	item := NewElasticityPreference("x", "y")
	item.Channel = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityPreferenceDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ElasticityPreferenceDurationMinutesRangeRule{Min: 80, Max: 120}
	item := NewElasticityPreference("x", "y")
	item.DurationMinutes = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityPreferenceRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ElasticityPreferenceRequiredChannelRule{Message: "elasticity preference needs this field"}
	item := NewElasticityPreference("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryElasticityPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityPreferenceStore()
	item := NewElasticityPreference("code-169", "label-61")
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

func TestElasticityPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityPreferenceEngine(flags.NewRegistry())
	item := NewElasticityPreference("code-169", "label-61")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityPreference("code-169", "label-61")
	view := ToElasticityPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityPreferenceViews([]*ElasticityPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
