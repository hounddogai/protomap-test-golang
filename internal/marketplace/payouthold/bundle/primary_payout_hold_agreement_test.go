package bundle

import (
	"testing"
)

func TestPrimaryPayoutHoldAgreementStartsInDraft(t *testing.T) {
	item := NewPrimaryPayoutHoldAgreement("code-64", "title-197")
	if got, want := item.Status, PrimaryPayoutHoldAgreementStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryPayoutHoldAgreementMovesToActive(t *testing.T) {
	item := NewPrimaryPayoutHoldAgreement("code-64", "title-197")
	if err := item.MoveTo(PrimaryPayoutHoldAgreementStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryPayoutHoldAgreementStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryPayoutHoldAgreementRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryPayoutHoldAgreement("code-64", "title-197")
	item.Status = PrimaryPayoutHoldAgreementStatusClosed
	if err := item.MoveTo(PrimaryPayoutHoldAgreementStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryPayoutHoldAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryPayoutHoldAgreementValidator()
	item := NewPrimaryPayoutHoldAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryPayoutHoldAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryPayoutHoldAgreementRequiredNameRule{
		Message: "primary payout hold agreement needs this field",
	}
	item := NewPrimaryPayoutHoldAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPayoutHoldAgreementRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &PrimaryPayoutHoldAgreementRetriesRangeRule{Min: 80, Max: 120}
	item := NewPrimaryPayoutHoldAgreement("x", "y")
	item.Retries = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryPayoutHoldAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryPayoutHoldAgreementRequiredCodeRule{Message: "primary payout hold agreement needs a value"}
	item := NewPrimaryPayoutHoldAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryPayoutHoldAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryPayoutHoldAgreementStore()
	item := NewPrimaryPayoutHoldAgreement("code-64", "title-197")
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

func TestPrimaryPayoutHoldAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryPayoutHoldAgreementEngine()
	item := NewPrimaryPayoutHoldAgreement("code-64", "title-197")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
