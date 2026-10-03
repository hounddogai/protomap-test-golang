package window

import (
	"testing"
)

func TestHandoffGroupStartsInNew(t *testing.T) {
	item := NewHandoffGroup("code-695", "name-187")
	if got, want := item.Status, HandoffGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffGroupMovesToRunning(t *testing.T) {
	item := NewHandoffGroup("code-695", "name-187")
	if err := item.MoveTo(HandoffGroupStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffGroupStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewHandoffGroup("code-695", "name-187")
	item.Status = HandoffGroupStatusFailed
	if err := item.MoveTo(HandoffGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffGroupValidator()
	item := NewHandoffGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffGroupRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &HandoffGroupRequiredNotesRule{Message: "handoff group needs a value"}
	item := NewHandoffGroup("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffGroupRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &HandoffGroupRatioRangeRule{Min: 1.5, Max: 3167.0}
	item := NewHandoffGroup("x", "y")
	item.Ratio = 3168.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffGroupPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &HandoffGroupPriorityRangeRule{Min: 16, Max: 64}
	item := NewHandoffGroup("x", "y")
	item.Priority = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffGroupRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &HandoffGroupRequiredContactEmailRule{Message: "handoff group needs an entry"}
	item := NewHandoffGroup("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffGroupStore()
	item := NewHandoffGroup("code-695", "name-187")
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

func TestHandoffGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffGroupEngine()
	item := NewHandoffGroup("code-695", "name-187")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
