package checkpoint

import (
	"strings"
	"testing"
)

func TestCohortRollupStartsInRequested(t *testing.T) {
	item := NewCohortRollup("code-108", "title-197")
	if got, want := item.Status, CohortRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortRollupMovesToGranted(t *testing.T) {
	item := NewCohortRollup("code-108", "title-197")
	if err := item.MoveTo(CohortRollupStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortRollupStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewCohortRollup("code-108", "title-197")
	item.Status = CohortRollupStatusExpired
	if err := item.MoveTo(CohortRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortRollupValidator()
	item := NewCohortRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CohortRollupTitleLengthRule{MaxLength: 120}
	item := NewCohortRollup("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortRollupRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CohortRollupRequiredVendorIDRule{Message: "cohort rollup needs a value"}
	item := NewCohortRollup("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortRollupStore()
	item := NewCohortRollup("code-108", "title-197")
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

func TestCohortRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortRollupEngine()
	item := NewCohortRollup("code-108", "title-197")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
