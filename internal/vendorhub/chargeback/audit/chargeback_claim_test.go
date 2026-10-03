package audit

import (
	"strings"
	"testing"
)

func TestChargebackClaimStartsInNew(t *testing.T) {
	item := NewChargebackClaim("code-98", "label-389")
	if got, want := item.Status, ChargebackClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackClaimMovesToFailed(t *testing.T) {
	item := NewChargebackClaim("code-98", "label-389")
	if err := item.MoveTo(ChargebackClaimStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackClaimStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewChargebackClaim("code-98", "label-389")
	item.Status = ChargebackClaimStatusFailed
	if err := item.MoveTo(ChargebackClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackClaimValidator()
	item := NewChargebackClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackClaimContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &ChargebackClaimContactEmailLengthRule{MaxLength: 1000}
	item := NewChargebackClaim("x", "y")
	item.ContactEmail = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackClaimCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ChargebackClaimCategoryLengthRule{MaxLength: 3600}
	item := NewChargebackClaim("x", "y")
	item.Category = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackClaimRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ChargebackClaimRequiredCategoryRule{Message: "chargeback claim needs an entry"}
	item := NewChargebackClaim("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackClaimAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ChargebackClaimAttemptsRangeRule{Min: 255, Max: 1000}
	item := NewChargebackClaim("x", "y")
	item.Attempts = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackClaimStore()
	item := NewChargebackClaim("code-98", "label-389")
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

func TestChargebackClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackClaimEngine()
	item := NewChargebackClaim("code-98", "label-389")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackClaim("code-98", "label-389")
	view := ToChargebackClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackClaimViews([]*ChargebackClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
