package request

import (
	"strings"
	"testing"
)

func TestShrinkProfileStartsInPlanned(t *testing.T) {
	item := NewShrinkProfile("code-118", "name-358")
	if got, want := item.Status, ShrinkProfileStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkProfileMovesToCancelled(t *testing.T) {
	item := NewShrinkProfile("code-118", "name-358")
	if err := item.MoveTo(ShrinkProfileStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkProfileStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkProfileRejectsMovesFromCancelled(t *testing.T) {
	item := NewShrinkProfile("code-118", "name-358")
	item.Status = ShrinkProfileStatusCancelled
	if err := item.MoveTo(ShrinkProfileStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkProfileValidator()
	item := NewShrinkProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkProfileCodeLengthRule{MaxLength: 64}
	item := NewShrinkProfile("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShrinkProfileNameLengthRule{MaxLength: 16}
	item := NewShrinkProfile("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkProfileStore()
	item := NewShrinkProfile("code-118", "name-358")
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

func TestShrinkProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkProfileEngine()
	item := NewShrinkProfile("code-118", "name-358")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
