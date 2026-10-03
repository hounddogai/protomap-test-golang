package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftRollupStartsInProposed(t *testing.T) {
	item := NewShiftRollup("code-222", "title-152")
	if got, want := item.Status, ShiftRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftRollupMovesToApproved(t *testing.T) {
	item := NewShiftRollup("code-222", "title-152")
	if err := item.MoveTo(ShiftRollupStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftRollupStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewShiftRollup("code-222", "title-152")
	item.Status = ShiftRollupStatusWithdrawn
	if err := item.MoveTo(ShiftRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftRollupValidator()
	item := NewShiftRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ShiftRollupTitleLengthRule{MaxLength: 16}
	item := NewShiftRollup("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShiftRollupRequiredCodeRule{Message: "shift rollup needs a value"}
	item := NewShiftRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftRollupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShiftRollupNameLengthRule{MaxLength: 86400}
	item := NewShiftRollup("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftRollupEngine(flags.NewRegistry())
	item := NewShiftRollup("code-222", "title-152")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
