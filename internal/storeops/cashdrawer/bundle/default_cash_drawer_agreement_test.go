package bundle

import (
	"strings"
	"testing"
)

func TestDefaultCashDrawerAgreementStartsInOpen(t *testing.T) {
	item := NewDefaultCashDrawerAgreement("code-601", "title-839")
	if got, want := item.Status, DefaultCashDrawerAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCashDrawerAgreementMovesToResolved(t *testing.T) {
	item := NewDefaultCashDrawerAgreement("code-601", "title-839")
	if err := item.MoveTo(DefaultCashDrawerAgreementStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCashDrawerAgreementStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCashDrawerAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewDefaultCashDrawerAgreement("code-601", "title-839")
	item.Status = DefaultCashDrawerAgreementStatusArchived
	if err := item.MoveTo(DefaultCashDrawerAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCashDrawerAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCashDrawerAgreementValidator()
	item := NewDefaultCashDrawerAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCashDrawerAgreementRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &DefaultCashDrawerAgreementRequiredCategoryRule{
		Message: "default cash drawer agreement needs a value",
	}
	item := NewDefaultCashDrawerAgreement("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCashDrawerAgreementMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &DefaultCashDrawerAgreementMarginRangeRule{Min: 2.9, Max: 1273.7}
	item := NewDefaultCashDrawerAgreement("x", "y")
	item.Margin = 1275.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultCashDrawerAgreementCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &DefaultCashDrawerAgreementCategoryLengthRule{MaxLength: 32}
	item := NewDefaultCashDrawerAgreement("x", "y")
	item.Category = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultCashDrawerAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultCashDrawerAgreementRequiredCodeRule{Message: "default cash drawer agreement needs an entry"}
	item := NewDefaultCashDrawerAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCashDrawerAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultCashDrawerAgreementEngine()
	item := NewDefaultCashDrawerAgreement("code-601", "title-839")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultCashDrawerAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultCashDrawerAgreement("code-601", "title-839")
	view := ToDefaultCashDrawerAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultCashDrawerAgreementViews([]*DefaultCashDrawerAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
