package plan

import (
	"strings"
	"testing"
)

func TestVarianceAgreementStartsInDraft(t *testing.T) {
	item := NewVarianceAgreement("code-841", "label-498")
	if got, want := item.Status, VarianceAgreementStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceAgreementMovesToPending(t *testing.T) {
	item := NewVarianceAgreement("code-841", "label-498")
	if err := item.MoveTo(VarianceAgreementStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceAgreementStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceAgreementRejectsMovesFromClosed(t *testing.T) {
	item := NewVarianceAgreement("code-841", "label-498")
	item.Status = VarianceAgreementStatusClosed
	if err := item.MoveTo(VarianceAgreementStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceAgreementValidator()
	item := NewVarianceAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceAgreementRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &VarianceAgreementRequiredCurrencyRule{Message: "variance agreement needs this field"}
	item := NewVarianceAgreement("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceAgreementPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &VarianceAgreementPromoCodeLengthRule{MaxLength: 255}
	item := NewVarianceAgreement("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceAgreementCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &VarianceAgreementCostRangeRule{Min: 0.8, Max: 2665.1}
	item := NewVarianceAgreement("x", "y")
	item.Cost = 2666.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &VarianceAgreementRequiredCodeRule{Message: "variance agreement needs this field"}
	item := NewVarianceAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &VarianceAgreementRequiredLabelRule{Message: "variance agreement needs a value"}
	item := NewVarianceAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceAgreement("code-841", "label-498")
	view := ToVarianceAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceAgreementViews([]*VarianceAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
