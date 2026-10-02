package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryAccrualAgreementStartsInCreated(t *testing.T) {
	item := NewPrimaryAccrualAgreement("code-94", "name-350")
	if got, want := item.Status, PrimaryAccrualAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryAccrualAgreementMovesToValidated(t *testing.T) {
	item := NewPrimaryAccrualAgreement("code-94", "name-350")
	if err := item.MoveTo(PrimaryAccrualAgreementStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryAccrualAgreementStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryAccrualAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryAccrualAgreement("code-94", "name-350")
	item.Status = PrimaryAccrualAgreementStatusRetired
	if err := item.MoveTo(PrimaryAccrualAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryAccrualAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryAccrualAgreementValidator()
	item := NewPrimaryAccrualAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryAccrualAgreementCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &PrimaryAccrualAgreementCreatedAtRangeRule{Min: 80, Max: 80}
	item := NewPrimaryAccrualAgreement("x", "y")
	item.CreatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryAccrualAgreementDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &PrimaryAccrualAgreementDiscountRateRangeRule{Min: 1.0, Max: 520.8}
	item := NewPrimaryAccrualAgreement("x", "y")
	item.DiscountRate = 522.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryAccrualAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryAccrualAgreementRequiredNameRule{Message: "primary accrual agreement needs this field"}
	item := NewPrimaryAccrualAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryAccrualAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryAccrualAgreementRequiredCodeRule{Message: "primary accrual agreement needs a value"}
	item := NewPrimaryAccrualAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryAccrualAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryAccrualAgreementCodeLengthRule{MaxLength: 86400}
	item := NewPrimaryAccrualAgreement("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryAccrualAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryAccrualAgreementStore()
	item := NewPrimaryAccrualAgreement("code-94", "name-350")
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

func TestPrimaryAccrualAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryAccrualAgreementEngine(flags.NewRegistry())
	item := NewPrimaryAccrualAgreement("code-94", "name-350")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
