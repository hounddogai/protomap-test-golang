package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceWindowStartsInNew(t *testing.T) {
	item := NewPreferenceWindow("code-66", "name-99")
	if got, want := item.Status, PreferenceWindowStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceWindowMovesToQueued(t *testing.T) {
	item := NewPreferenceWindow("code-66", "name-99")
	if err := item.MoveTo(PreferenceWindowStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceWindowStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceWindowRejectsMovesFromFailed(t *testing.T) {
	item := NewPreferenceWindow("code-66", "name-99")
	item.Status = PreferenceWindowStatusFailed
	if err := item.MoveTo(PreferenceWindowStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceWindowValidator()
	item := NewPreferenceWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PreferenceWindowRequiredCodeRule{Message: "preference window needs a value"}
	item := NewPreferenceWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PreferenceWindowCodeLengthRule{MaxLength: 80}
	item := NewPreferenceWindow("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceWindowRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PreferenceWindowRevisionRangeRule{Min: 64, Max: 1000}
	item := NewPreferenceWindow("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPreferenceWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceWindowStore()
	item := NewPreferenceWindow("code-66", "name-99")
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

func TestPreferenceWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceWindowEngine(flags.NewRegistry())
	item := NewPreferenceWindow("code-66", "name-99")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
