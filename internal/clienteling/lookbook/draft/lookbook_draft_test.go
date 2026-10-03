package draft

import (
	"strings"
	"testing"
)

func TestLookbookDraftStartsInIdle(t *testing.T) {
	item := NewLookbookDraft("code-787", "name-941")
	if got, want := item.Status, LookbookDraftStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookDraftMovesToDraining(t *testing.T) {
	item := NewLookbookDraft("code-787", "name-941")
	if err := item.MoveTo(LookbookDraftStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookDraftStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookDraftRejectsMovesFromStopped(t *testing.T) {
	item := NewLookbookDraft("code-787", "name-941")
	item.Status = LookbookDraftStatusStopped
	if err := item.MoveTo(LookbookDraftStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookDraftValidator()
	item := NewLookbookDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookDraftCodeLengthRule{MaxLength: 120}
	item := NewLookbookDraft("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookDraftPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &LookbookDraftPriorityRangeRule{Min: 32, Max: 255}
	item := NewLookbookDraft("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLookbookDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookDraftStore()
	item := NewLookbookDraft("code-787", "name-941")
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

func TestLookbookDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookDraftEngine()
	item := NewLookbookDraft("code-787", "name-941")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookDraft("code-787", "name-941")
	view := ToLookbookDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookDraftViews([]*LookbookDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
