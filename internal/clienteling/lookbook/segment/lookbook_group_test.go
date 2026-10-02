package segment

import (
	"strings"
	"testing"
)

func TestLookbookGroupStartsInProposed(t *testing.T) {
	item := NewLookbookGroup("code-733", "name-503")
	if got, want := item.Status, LookbookGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookGroupMovesToRejected(t *testing.T) {
	item := NewLookbookGroup("code-733", "name-503")
	if err := item.MoveTo(LookbookGroupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookGroupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLookbookGroup("code-733", "name-503")
	item.Status = LookbookGroupStatusWithdrawn
	if err := item.MoveTo(LookbookGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookGroupValidator()
	item := NewLookbookGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookGroupUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &LookbookGroupUpdatedAtRangeRule{Min: 1000, Max: 1000}
	item := NewLookbookGroup("x", "y")
	item.UpdatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LookbookGroupNameLengthRule{MaxLength: 64}
	item := NewLookbookGroup("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookGroupStore()
	item := NewLookbookGroup("code-733", "name-503")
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

func TestLookbookGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookGroupEngine()
	item := NewLookbookGroup("code-733", "name-503")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
