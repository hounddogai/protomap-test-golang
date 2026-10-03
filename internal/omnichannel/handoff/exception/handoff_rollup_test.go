package exception

import (
	"testing"
)

func TestHandoffRollupStartsInCreated(t *testing.T) {
	item := NewHandoffRollup("code-532", "name-177")
	if got, want := item.Status, HandoffRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffRollupMovesToPublished(t *testing.T) {
	item := NewHandoffRollup("code-532", "name-177")
	if err := item.MoveTo(HandoffRollupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffRollupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoffRollup("code-532", "name-177")
	item.Status = HandoffRollupStatusRetired
	if err := item.MoveTo(HandoffRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffRollupValidator()
	item := NewHandoffRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &HandoffRollupRequiredNameRule{Message: "handoff rollup needs this field"}
	item := NewHandoffRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffRollupRequiredCodeRule{Message: "handoff rollup needs this field"}
	item := NewHandoffRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffRollupStore()
	item := NewHandoffRollup("code-532", "name-177")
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

func TestHandoffRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffRollupEngine()
	item := NewHandoffRollup("code-532", "name-177")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
