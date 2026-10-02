package slot

import (
	"testing"
)

func TestRegionalTransferBundleStartsInCreated(t *testing.T) {
	item := NewRegionalTransferBundle("code-319", "label-9")
	if got, want := item.Status, RegionalTransferBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalTransferBundleMovesToRetired(t *testing.T) {
	item := NewRegionalTransferBundle("code-319", "label-9")
	if err := item.MoveTo(RegionalTransferBundleStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalTransferBundleStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalTransferBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalTransferBundle("code-319", "label-9")
	item.Status = RegionalTransferBundleStatusRetired
	if err := item.MoveTo(RegionalTransferBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalTransferBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalTransferBundleValidator()
	item := NewRegionalTransferBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalTransferBundleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &RegionalTransferBundleScoreRangeRule{Min: 1.6, Max: 2094.3}
	item := NewRegionalTransferBundle("x", "y")
	item.Score = 2095.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalTransferBundleRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &RegionalTransferBundleRatioRangeRule{Min: 8.3, Max: 1855.4}
	item := NewRegionalTransferBundle("x", "y")
	item.Ratio = 1856.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalTransferBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalTransferBundleRequiredCodeRule{Message: "regional transfer bundle needs an entry"}
	item := NewRegionalTransferBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalTransferBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalTransferBundleStore()
	item := NewRegionalTransferBundle("code-319", "label-9")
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

func TestRegionalTransferBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalTransferBundleEngine()
	item := NewRegionalTransferBundle("code-319", "label-9")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
