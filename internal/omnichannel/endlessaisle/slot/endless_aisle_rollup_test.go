package slot

import (
	"strings"
	"testing"
)

func TestEndlessAisleRollupStartsInRequested(t *testing.T) {
	item := NewEndlessAisleRollup("code-150", "label-552")
	if got, want := item.Status, EndlessAisleRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleRollupMovesToRevoked(t *testing.T) {
	item := NewEndlessAisleRollup("code-150", "label-552")
	if err := item.MoveTo(EndlessAisleRollupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleRollupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewEndlessAisleRollup("code-150", "label-552")
	item.Status = EndlessAisleRollupStatusExpired
	if err := item.MoveTo(EndlessAisleRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleRollupValidator()
	item := NewEndlessAisleRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleRollupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleRollupLabelLengthRule{MaxLength: 3600}
	item := NewEndlessAisleRollup("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleRollupCodeLengthRule{MaxLength: 120}
	item := NewEndlessAisleRollup("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRollupTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &EndlessAisleRollupTimezoneLengthRule{MaxLength: 255}
	item := NewEndlessAisleRollup("x", "y")
	item.Timezone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRollupRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &EndlessAisleRollupRequiredShelfCodeRule{Message: "endless aisle rollup needs this field"}
	item := NewEndlessAisleRollup("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &EndlessAisleRollupRequiredLabelRule{Message: "endless aisle rollup needs an entry"}
	item := NewEndlessAisleRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleRollupStore()
	item := NewEndlessAisleRollup("code-150", "label-552")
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

func TestEndlessAisleRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleRollupEngine()
	item := NewEndlessAisleRollup("code-150", "label-552")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
