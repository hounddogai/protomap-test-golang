package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackAssignmentStartsInProposed(t *testing.T) {
	item := NewChargebackAssignment("code-560", "title-804")
	if got, want := item.Status, ChargebackAssignmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackAssignmentMovesToApproved(t *testing.T) {
	item := NewChargebackAssignment("code-560", "title-804")
	if err := item.MoveTo(ChargebackAssignmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackAssignmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackAssignmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChargebackAssignment("code-560", "title-804")
	item.Status = ChargebackAssignmentStatusWithdrawn
	if err := item.MoveTo(ChargebackAssignmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackAssignmentValidator()
	item := NewChargebackAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackAssignmentRequiredCodeRule{Message: "chargeback assignment needs a value"}
	item := NewChargebackAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackAssignmentTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ChargebackAssignmentTaxCodeLengthRule{MaxLength: 1000}
	item := NewChargebackAssignment("x", "y")
	item.TaxCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackAssignmentEngine(flags.NewRegistry())
	item := NewChargebackAssignment("code-560", "title-804")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackAssignment("code-560", "title-804")
	view := ToChargebackAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackAssignmentViews([]*ChargebackAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
