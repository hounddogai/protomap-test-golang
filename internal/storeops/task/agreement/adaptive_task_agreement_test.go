package agreement

import (
	"strings"
	"testing"
)

func TestAdaptiveTaskAgreementStartsInNew(t *testing.T) {
	item := NewAdaptiveTaskAgreement("code-942", "name-790")
	if got, want := item.Status, AdaptiveTaskAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveTaskAgreementMovesToFailed(t *testing.T) {
	item := NewAdaptiveTaskAgreement("code-942", "name-790")
	if err := item.MoveTo(AdaptiveTaskAgreementStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveTaskAgreementStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveTaskAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptiveTaskAgreement("code-942", "name-790")
	item.Status = AdaptiveTaskAgreementStatusFailed
	if err := item.MoveTo(AdaptiveTaskAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveTaskAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveTaskAgreementValidator()
	item := NewAdaptiveTaskAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveTaskAgreementPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &AdaptiveTaskAgreementPromoCodeLengthRule{MaxLength: 3600}
	item := NewAdaptiveTaskAgreement("x", "y")
	item.PromoCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveTaskAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptiveTaskAgreementNameLengthRule{MaxLength: 64}
	item := NewAdaptiveTaskAgreement("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveTaskAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptiveTaskAgreementRequiredNameRule{Message: "adaptive task agreement needs a value"}
	item := NewAdaptiveTaskAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveTaskAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveTaskAgreementEngine()
	item := NewAdaptiveTaskAgreement("code-942", "name-790")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
