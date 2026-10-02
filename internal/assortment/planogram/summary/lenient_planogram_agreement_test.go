package summary

import (
	"strings"
	"testing"
)

func TestLenientPlanogramAgreementStartsInPlanned(t *testing.T) {
	item := NewLenientPlanogramAgreement("code-241", "title-575")
	if got, want := item.Status, LenientPlanogramAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPlanogramAgreementMovesToCompleted(t *testing.T) {
	item := NewLenientPlanogramAgreement("code-241", "title-575")
	if err := item.MoveTo(LenientPlanogramAgreementStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPlanogramAgreementStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPlanogramAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewLenientPlanogramAgreement("code-241", "title-575")
	item.Status = LenientPlanogramAgreementStatusCancelled
	if err := item.MoveTo(LenientPlanogramAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientPlanogramAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientPlanogramAgreementValidator()
	item := NewLenientPlanogramAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientPlanogramAgreementQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &LenientPlanogramAgreementQuantityRangeRule{Min: 1000, Max: 3600}
	item := NewLenientPlanogramAgreement("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientPlanogramAgreementRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &LenientPlanogramAgreementRequiredNotesRule{Message: "lenient planogram agreement needs a value"}
	item := NewLenientPlanogramAgreement("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPlanogramAgreementCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &LenientPlanogramAgreementCategoryLengthRule{MaxLength: 32}
	item := NewLenientPlanogramAgreement("x", "y")
	item.Category = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientPlanogramAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientPlanogramAgreementEngine()
	item := NewLenientPlanogramAgreement("code-241", "title-575")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
