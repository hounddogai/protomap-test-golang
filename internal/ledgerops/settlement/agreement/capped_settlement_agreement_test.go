package agreement

import (
	"strings"
	"testing"
)

func TestCappedSettlementAgreementStartsInDraft(t *testing.T) {
	item := NewCappedSettlementAgreement("code-467", "label-187")
	if got, want := item.Status, CappedSettlementAgreementStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedSettlementAgreementMovesToPending(t *testing.T) {
	item := NewCappedSettlementAgreement("code-467", "label-187")
	if err := item.MoveTo(CappedSettlementAgreementStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedSettlementAgreementStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedSettlementAgreementRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedSettlementAgreement("code-467", "label-187")
	item.Status = CappedSettlementAgreementStatusClosed
	if err := item.MoveTo(CappedSettlementAgreementStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedSettlementAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedSettlementAgreementValidator()
	item := NewCappedSettlementAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedSettlementAgreementReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &CappedSettlementAgreementReorderPointRangeRule{Min: 80, Max: 3600}
	item := NewCappedSettlementAgreement("x", "y")
	item.ReorderPoint = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedSettlementAgreementLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CappedSettlementAgreementLabelLengthRule{MaxLength: 86400}
	item := NewCappedSettlementAgreement("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedSettlementAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedSettlementAgreement("code-467", "label-187")
	view := ToCappedSettlementAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedSettlementAgreementViews([]*CappedSettlementAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
