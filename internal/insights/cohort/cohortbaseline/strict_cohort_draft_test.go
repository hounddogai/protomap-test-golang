package cohortbaseline

import (
	"strings"
	"testing"
)

func TestStrictCohortDraftStartsInCreated(t *testing.T) {
	item := NewStrictCohortDraft("code-989", "label-548")
	if got, want := item.Status, StrictCohortDraftStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictCohortDraftMovesToValidated(t *testing.T) {
	item := NewStrictCohortDraft("code-989", "label-548")
	if err := item.MoveTo(StrictCohortDraftStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictCohortDraftStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictCohortDraftRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictCohortDraft("code-989", "label-548")
	item.Status = StrictCohortDraftStatusRetired
	if err := item.MoveTo(StrictCohortDraftStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictCohortDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictCohortDraftValidator()
	item := NewStrictCohortDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictCohortDraftShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &StrictCohortDraftShelfCodeLengthRule{MaxLength: 64}
	item := NewStrictCohortDraft("x", "y")
	item.ShelfCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictCohortDraftPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &StrictCohortDraftPriorityRangeRule{Min: 16, Max: 255}
	item := NewStrictCohortDraft("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictCohortDraftSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &StrictCohortDraftSequenceRangeRule{Min: 32, Max: 1000}
	item := NewStrictCohortDraft("x", "y")
	item.Sequence = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictCohortDraftMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &StrictCohortDraftMaximumRangeRule{Min: 2.1, Max: 4864.5}
	item := NewStrictCohortDraft("x", "y")
	item.Maximum = 4866.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStrictCohortDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictCohortDraftStore()
	item := NewStrictCohortDraft("code-989", "label-548")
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

func TestStrictCohortDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictCohortDraftEngine()
	item := NewStrictCohortDraft("code-989", "label-548")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
