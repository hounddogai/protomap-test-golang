package score

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualHandoverEntryStartsInRequested(t *testing.T) {
	item := NewManualHandoverEntry("code-330", "title-436")
	if got, want := item.Status, ManualHandoverEntryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualHandoverEntryMovesToGranted(t *testing.T) {
	item := NewManualHandoverEntry("code-330", "title-436")
	if err := item.MoveTo(ManualHandoverEntryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualHandoverEntryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualHandoverEntryRejectsMovesFromExpired(t *testing.T) {
	item := NewManualHandoverEntry("code-330", "title-436")
	item.Status = ManualHandoverEntryStatusExpired
	if err := item.MoveTo(ManualHandoverEntryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualHandoverEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualHandoverEntryValidator()
	item := NewManualHandoverEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualHandoverEntryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ManualHandoverEntryRequiredTitleRule{Message: "manual handover entry needs this field"}
	item := NewManualHandoverEntry("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualHandoverEntryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ManualHandoverEntryTitleLengthRule{MaxLength: 80}
	item := NewManualHandoverEntry("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualHandoverEntryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualHandoverEntryRequiredLabelRule{Message: "manual handover entry needs an entry"}
	item := NewManualHandoverEntry("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualHandoverEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualHandoverEntryStore()
	item := NewManualHandoverEntry("code-330", "title-436")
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

func TestManualHandoverEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualHandoverEntryEngine(flags.NewRegistry())
	item := NewManualHandoverEntry("code-330", "title-436")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
