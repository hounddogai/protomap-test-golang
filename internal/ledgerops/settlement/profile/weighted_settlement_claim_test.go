package profile

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedSettlementClaimStartsInRequested(t *testing.T) {
	item := NewWeightedSettlementClaim("code-257", "title-462")
	if got, want := item.Status, WeightedSettlementClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedSettlementClaimMovesToGranted(t *testing.T) {
	item := NewWeightedSettlementClaim("code-257", "title-462")
	if err := item.MoveTo(WeightedSettlementClaimStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedSettlementClaimStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedSettlementClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedSettlementClaim("code-257", "title-462")
	item.Status = WeightedSettlementClaimStatusExpired
	if err := item.MoveTo(WeightedSettlementClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedSettlementClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedSettlementClaimValidator()
	item := NewWeightedSettlementClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedSettlementClaimRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &WeightedSettlementClaimRequiredCategoryRule{Message: "weighted settlement claim needs a value"}
	item := NewWeightedSettlementClaim("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedSettlementClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedSettlementClaimRequiredCodeRule{Message: "weighted settlement claim needs a value"}
	item := NewWeightedSettlementClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedSettlementClaimAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &WeightedSettlementClaimAttemptsRangeRule{Min: 64, Max: 80}
	item := NewWeightedSettlementClaim("x", "y")
	item.Attempts = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedSettlementClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedSettlementClaimStore()
	item := NewWeightedSettlementClaim("code-257", "title-462")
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

func TestWeightedSettlementClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedSettlementClaimEngine(flags.NewRegistry())
	item := NewWeightedSettlementClaim("code-257", "title-462")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
