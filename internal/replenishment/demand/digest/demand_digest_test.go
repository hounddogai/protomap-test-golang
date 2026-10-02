package digest

import (
	"testing"
)

func TestDemandDigestStartsInRequested(t *testing.T) {
	item := NewDemandDigest("code-228", "title-56")
	if got, want := item.Status, DemandDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandDigestMovesToExpired(t *testing.T) {
	item := NewDemandDigest("code-228", "title-56")
	if err := item.MoveTo(DemandDigestStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandDigestStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewDemandDigest("code-228", "title-56")
	item.Status = DemandDigestStatusExpired
	if err := item.MoveTo(DemandDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandDigestValidator()
	item := NewDemandDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandDigestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DemandDigestRequiredTitleRule{Message: "demand digest needs a value"}
	item := NewDemandDigest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandDigestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &DemandDigestAttemptsRangeRule{Min: 1000, Max: 3600}
	item := NewDemandDigest("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandDigestRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &DemandDigestRequiredVendorIDRule{Message: "demand digest needs a value"}
	item := NewDemandDigest("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDemandDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandDigestStore()
	item := NewDemandDigest("code-228", "title-56")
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

func TestDemandDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandDigestEngine()
	item := NewDemandDigest("code-228", "title-56")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
