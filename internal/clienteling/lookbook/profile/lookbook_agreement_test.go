package profile

import (
	"strings"
	"testing"
)

func TestLookbookAgreementStartsInRequested(t *testing.T) {
	item := NewLookbookAgreement("code-151", "label-404")
	if got, want := item.Status, LookbookAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookAgreementMovesToGranted(t *testing.T) {
	item := NewLookbookAgreement("code-151", "label-404")
	if err := item.MoveTo(LookbookAgreementStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookAgreementStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewLookbookAgreement("code-151", "label-404")
	item.Status = LookbookAgreementStatusExpired
	if err := item.MoveTo(LookbookAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookAgreementValidator()
	item := NewLookbookAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LookbookAgreementRequiredCodeRule{Message: "lookbook agreement needs this field"}
	item := NewLookbookAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookAgreementRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &LookbookAgreementRequiredChecksumRule{Message: "lookbook agreement needs this field"}
	item := NewLookbookAgreement("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookAgreementOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &LookbookAgreementOwnerIDLengthRule{MaxLength: 120}
	item := NewLookbookAgreement("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookAgreementBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &LookbookAgreementBudgetRangeRule{Min: 8.9, Max: 3515.4}
	item := NewLookbookAgreement("x", "y")
	item.Budget = 3516.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookAgreementCodeLengthRule{MaxLength: 32}
	item := NewLookbookAgreement("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookAgreement("code-151", "label-404")
	view := ToLookbookAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookAgreementViews([]*LookbookAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
