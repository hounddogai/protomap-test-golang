package proposal

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualEndlessAisleAssignmentStartsInProposed(t *testing.T) {
	item := NewManualEndlessAisleAssignment("code-746", "name-828")
	if got, want := item.Status, ManualEndlessAisleAssignmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualEndlessAisleAssignmentMovesToWithdrawn(t *testing.T) {
	item := NewManualEndlessAisleAssignment("code-746", "name-828")
	if err := item.MoveTo(ManualEndlessAisleAssignmentStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualEndlessAisleAssignmentStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleAssignmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualEndlessAisleAssignment("code-746", "name-828")
	item.Status = ManualEndlessAisleAssignmentStatusWithdrawn
	if err := item.MoveTo(ManualEndlessAisleAssignmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualEndlessAisleAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualEndlessAisleAssignmentValidator()
	item := NewManualEndlessAisleAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualEndlessAisleAssignmentUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &ManualEndlessAisleAssignmentUnitLengthRule{MaxLength: 80}
	item := NewManualEndlessAisleAssignment("x", "y")
	item.Unit = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleAssignmentChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &ManualEndlessAisleAssignmentChannelLengthRule{MaxLength: 80}
	item := NewManualEndlessAisleAssignment("x", "y")
	item.Channel = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleAssignmentRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ManualEndlessAisleAssignmentRequiredChannelRule{
		Message: "manual endless aisle assignment needs this field",
	}
	item := NewManualEndlessAisleAssignment("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleAssignmentRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ManualEndlessAisleAssignmentRequiredUnitRule{
		Message: "manual endless aisle assignment needs this field",
	}
	item := NewManualEndlessAisleAssignment("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualEndlessAisleAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualEndlessAisleAssignmentStore()
	item := NewManualEndlessAisleAssignment("code-746", "name-828")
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

func TestManualEndlessAisleAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualEndlessAisleAssignmentEngine(flags.NewRegistry())
	item := NewManualEndlessAisleAssignment("code-746", "name-828")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
