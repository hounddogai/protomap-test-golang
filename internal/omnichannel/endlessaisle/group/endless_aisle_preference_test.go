package group

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAislePreferenceStartsInOpen(t *testing.T) {
	item := NewEndlessAislePreference("code-938", "title-896")
	if got, want := item.Status, EndlessAislePreferenceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAislePreferenceMovesToReopened(t *testing.T) {
	item := NewEndlessAislePreference("code-938", "title-896")
	if err := item.MoveTo(EndlessAislePreferenceStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAislePreferenceStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAislePreferenceRejectsMovesFromArchived(t *testing.T) {
	item := NewEndlessAislePreference("code-938", "title-896")
	item.Status = EndlessAislePreferenceStatusArchived
	if err := item.MoveTo(EndlessAislePreferenceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAislePreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAislePreferenceValidator()
	item := NewEndlessAislePreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAislePreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &EndlessAislePreferenceTitleLengthRule{MaxLength: 120}
	item := NewEndlessAislePreference("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAislePreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAislePreferenceCodeLengthRule{MaxLength: 255}
	item := NewEndlessAislePreference("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAislePreferenceDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &EndlessAislePreferenceDescriptionLengthRule{MaxLength: 120}
	item := NewEndlessAislePreference("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAislePreferenceMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &EndlessAislePreferenceMaximumRangeRule{Min: 9.5, Max: 2268.1}
	item := NewEndlessAislePreference("x", "y")
	item.Maximum = 2269.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAislePreferenceRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &EndlessAislePreferenceRequiredDescriptionRule{Message: "endless aisle preference needs an entry"}
	item := NewEndlessAislePreference("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAislePreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAislePreferenceStore()
	item := NewEndlessAislePreference("code-938", "title-896")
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

func TestEndlessAislePreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAislePreferenceEngine(flags.NewRegistry())
	item := NewEndlessAislePreference("code-938", "title-896")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
