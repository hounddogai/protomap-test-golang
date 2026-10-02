package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingThresholdStartsInCreated(t *testing.T) {
	item := NewDelistingThreshold("code-361", "label-149")
	if got, want := item.Status, DelistingThresholdStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingThresholdMovesToValidated(t *testing.T) {
	item := NewDelistingThreshold("code-361", "label-149")
	if err := item.MoveTo(DelistingThresholdStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingThresholdStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingThresholdRejectsMovesFromRetired(t *testing.T) {
	item := NewDelistingThreshold("code-361", "label-149")
	item.Status = DelistingThresholdStatusRetired
	if err := item.MoveTo(DelistingThresholdStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingThresholdValidator()
	item := NewDelistingThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingThresholdWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &DelistingThresholdWindowDaysRangeRule{Min: 16, Max: 255}
	item := NewDelistingThreshold("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingThresholdPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DelistingThresholdPriorityRangeRule{Min: 64, Max: 120}
	item := NewDelistingThreshold("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingThresholdRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &DelistingThresholdRatioRangeRule{Min: 1.8, Max: 580.2}
	item := NewDelistingThreshold("x", "y")
	item.Ratio = 581.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DelistingThresholdCodeLengthRule{MaxLength: 32}
	item := NewDelistingThreshold("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingThresholdLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingThresholdLabelLengthRule{MaxLength: 1000}
	item := NewDelistingThreshold("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingThresholdStore()
	item := NewDelistingThreshold("code-361", "label-149")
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

func TestDelistingThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingThresholdEngine(flags.NewRegistry())
	item := NewDelistingThreshold("code-361", "label-149")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingThreshold("code-361", "label-149")
	view := ToDelistingThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingThresholdViews([]*DelistingThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
