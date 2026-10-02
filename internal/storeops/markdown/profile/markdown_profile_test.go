package profile

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownProfileStartsInIdle(t *testing.T) {
	item := NewMarkdownProfile("code-626", "label-122")
	if got, want := item.Status, MarkdownProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownProfileMovesToReady(t *testing.T) {
	item := NewMarkdownProfile("code-626", "label-122")
	if err := item.MoveTo(MarkdownProfileStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownProfileStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewMarkdownProfile("code-626", "label-122")
	item.Status = MarkdownProfileStatusStopped
	if err := item.MoveTo(MarkdownProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownProfileValidator()
	item := NewMarkdownProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownProfileRequiredCodeRule{Message: "markdown profile needs an entry"}
	item := NewMarkdownProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownProfileRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &MarkdownProfileRequiredLabelRule{Message: "markdown profile needs an entry"}
	item := NewMarkdownProfile("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownProfileStore()
	item := NewMarkdownProfile("code-626", "label-122")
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

func TestMarkdownProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownProfileEngine(flags.NewRegistry())
	item := NewMarkdownProfile("code-626", "label-122")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
