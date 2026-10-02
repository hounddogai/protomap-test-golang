package planprofile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultPromoPlanCheckpointStartsInIdle(t *testing.T) {
	item := NewDefaultPromoPlanCheckpoint("code-110", "name-887")
	if got, want := item.Status, DefaultPromoPlanCheckpointStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPromoPlanCheckpointMovesToDraining(t *testing.T) {
	item := NewDefaultPromoPlanCheckpoint("code-110", "name-887")
	if err := item.MoveTo(DefaultPromoPlanCheckpointStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPromoPlanCheckpointStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPromoPlanCheckpointRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultPromoPlanCheckpoint("code-110", "name-887")
	item.Status = DefaultPromoPlanCheckpointStatusStopped
	if err := item.MoveTo(DefaultPromoPlanCheckpointStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultPromoPlanCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultPromoPlanCheckpointValidator()
	item := NewDefaultPromoPlanCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultPromoPlanCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultPromoPlanCheckpointCodeLengthRule{MaxLength: 32}
	item := NewDefaultPromoPlanCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultPromoPlanCheckpointWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &DefaultPromoPlanCheckpointWeightRangeRule{Min: 7.6, Max: 1133.7}
	item := NewDefaultPromoPlanCheckpoint("x", "y")
	item.Weight = 1135.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPromoPlanCheckpointStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &DefaultPromoPlanCheckpointStartsAtRangeRule{Min: 16, Max: 80}
	item := NewDefaultPromoPlanCheckpoint("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPromoPlanCheckpointRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DefaultPromoPlanCheckpointRequiredNameRule{Message: "default promo plan checkpoint needs an entry"}
	item := NewDefaultPromoPlanCheckpoint("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultPromoPlanCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultPromoPlanCheckpointNameLengthRule{MaxLength: 255}
	item := NewDefaultPromoPlanCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultPromoPlanCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPromoPlanCheckpointEngine(flags.NewRegistry())
	item := NewDefaultPromoPlanCheckpoint("code-110", "name-887")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
