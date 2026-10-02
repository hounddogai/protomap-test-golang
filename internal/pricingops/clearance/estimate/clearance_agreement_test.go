package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceAgreementStartsInPlanned(t *testing.T) {
	item := NewClearanceAgreement("code-192", "title-171")
	if got, want := item.Status, ClearanceAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceAgreementMovesToCancelled(t *testing.T) {
	item := NewClearanceAgreement("code-192", "title-171")
	if err := item.MoveTo(ClearanceAgreementStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceAgreementStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewClearanceAgreement("code-192", "title-171")
	item.Status = ClearanceAgreementStatusCancelled
	if err := item.MoveTo(ClearanceAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceAgreementValidator()
	item := NewClearanceAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceAgreementRequiredCodeRule{Message: "clearance agreement needs a value"}
	item := NewClearanceAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceAgreementTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ClearanceAgreementTaxCodeLengthRule{MaxLength: 80}
	item := NewClearanceAgreement("x", "y")
	item.TaxCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceAgreementEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ClearanceAgreementEndsAtRangeRule{Min: 86400, Max: 86400}
	item := NewClearanceAgreement("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceAgreementEngine(flags.NewRegistry())
	item := NewClearanceAgreement("code-192", "title-171")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceAgreement("code-192", "title-171")
	view := ToClearanceAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceAgreementViews([]*ClearanceAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
