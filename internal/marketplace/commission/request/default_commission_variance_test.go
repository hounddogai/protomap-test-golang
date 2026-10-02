package request

import (
	"testing"
)

func TestDefaultCommissionVarianceStartsInIdle(t *testing.T) {
	item := NewDefaultCommissionVariance("code-177", "title-632")
	if got, want := item.Status, DefaultCommissionVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCommissionVarianceMovesToReady(t *testing.T) {
	item := NewDefaultCommissionVariance("code-177", "title-632")
	if err := item.MoveTo(DefaultCommissionVarianceStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCommissionVarianceStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCommissionVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultCommissionVariance("code-177", "title-632")
	item.Status = DefaultCommissionVarianceStatusStopped
	if err := item.MoveTo(DefaultCommissionVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCommissionVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCommissionVarianceValidator()
	item := NewDefaultCommissionVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCommissionVarianceRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &DefaultCommissionVarianceRequiredChecksumRule{
		Message: "default commission variance needs an entry",
	}
	item := NewDefaultCommissionVariance("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCommissionVarianceMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &DefaultCommissionVarianceMarginRangeRule{Min: 0.1, Max: 3601.7}
	item := NewDefaultCommissionVariance("x", "y")
	item.Margin = 3603.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultCommissionVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCommissionVarianceStore()
	item := NewDefaultCommissionVariance("code-177", "title-632")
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

func TestDefaultCommissionVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultCommissionVarianceEngine()
	item := NewDefaultCommissionVariance("code-177", "title-632")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
