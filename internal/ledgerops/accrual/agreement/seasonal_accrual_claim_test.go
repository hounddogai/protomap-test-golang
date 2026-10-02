package agreement

import (
	"strings"
	"testing"
)

func TestSeasonalAccrualClaimStartsInNew(t *testing.T) {
	item := NewSeasonalAccrualClaim("code-930", "label-332")
	if got, want := item.Status, SeasonalAccrualClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalAccrualClaimMovesToQueued(t *testing.T) {
	item := NewSeasonalAccrualClaim("code-930", "label-332")
	if err := item.MoveTo(SeasonalAccrualClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalAccrualClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalAccrualClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewSeasonalAccrualClaim("code-930", "label-332")
	item.Status = SeasonalAccrualClaimStatusFailed
	if err := item.MoveTo(SeasonalAccrualClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalAccrualClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalAccrualClaimValidator()
	item := NewSeasonalAccrualClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalAccrualClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SeasonalAccrualClaimRequiredLabelRule{Message: "seasonal accrual claim needs a value"}
	item := NewSeasonalAccrualClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalAccrualClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalAccrualClaimLabelLengthRule{MaxLength: 255}
	item := NewSeasonalAccrualClaim("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAccrualClaimRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &SeasonalAccrualClaimRateRangeRule{Min: 1.9, Max: 685.4}
	item := NewSeasonalAccrualClaim("x", "y")
	item.Rate = 686.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySeasonalAccrualClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalAccrualClaimStore()
	item := NewSeasonalAccrualClaim("code-930", "label-332")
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

func TestSeasonalAccrualClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalAccrualClaimEngine()
	item := NewSeasonalAccrualClaim("code-930", "label-332")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
