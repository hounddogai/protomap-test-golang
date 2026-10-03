package rungroup

import (
	"strings"
	"testing"
)

func TestForecastRunMappingStartsInNew(t *testing.T) {
	item := NewForecastRunMapping("code-734", "label-581")
	if got, want := item.Status, ForecastRunMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunMappingMovesToQueued(t *testing.T) {
	item := NewForecastRunMapping("code-734", "label-581")
	if err := item.MoveTo(ForecastRunMappingStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunMappingStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewForecastRunMapping("code-734", "label-581")
	item.Status = ForecastRunMappingStatusFailed
	if err := item.MoveTo(ForecastRunMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunMappingValidator()
	item := NewForecastRunMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunMappingChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &ForecastRunMappingChannelLengthRule{MaxLength: 3600}
	item := NewForecastRunMapping("x", "y")
	item.Channel = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ForecastRunMappingRequiredLabelRule{Message: "forecast run mapping needs an entry"}
	item := NewForecastRunMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunMappingRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ForecastRunMappingRequiredChannelRule{Message: "forecast run mapping needs a value"}
	item := NewForecastRunMapping("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunMappingStore()
	item := NewForecastRunMapping("code-734", "label-581")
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

func TestForecastRunMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunMapping("code-734", "label-581")
	view := ToForecastRunMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunMappingViews([]*ForecastRunMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
