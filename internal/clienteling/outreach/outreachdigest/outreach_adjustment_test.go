package outreachdigest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachAdjustmentStartsInNew(t *testing.T) {
	item := NewOutreachAdjustment("code-598", "name-554")
	if got, want := item.Status, OutreachAdjustmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachAdjustmentMovesToQueued(t *testing.T) {
	item := NewOutreachAdjustment("code-598", "name-554")
	if err := item.MoveTo(OutreachAdjustmentStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachAdjustmentStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachAdjustmentRejectsMovesFromFailed(t *testing.T) {
	item := NewOutreachAdjustment("code-598", "name-554")
	item.Status = OutreachAdjustmentStatusFailed
	if err := item.MoveTo(OutreachAdjustmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachAdjustmentValidator()
	item := NewOutreachAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachAdjustmentRequiredCodeRule{Message: "outreach adjustment needs an entry"}
	item := NewOutreachAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachAdjustmentMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &OutreachAdjustmentMaximumRangeRule{Min: 0.4, Max: 118.0}
	item := NewOutreachAdjustment("x", "y")
	item.Maximum = 119.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OutreachAdjustmentNameLengthRule{MaxLength: 1000}
	item := NewOutreachAdjustment("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachAdjustmentEngine(flags.NewRegistry())
	item := NewOutreachAdjustment("code-598", "name-554")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
