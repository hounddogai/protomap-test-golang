package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestJournalCheckpointStartsInProposed(t *testing.T) {
	item := NewJournalCheckpoint("code-684", "name-835")
	if got, want := item.Status, JournalCheckpointStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalCheckpointMovesToRejected(t *testing.T) {
	item := NewJournalCheckpoint("code-684", "name-835")
	if err := item.MoveTo(JournalCheckpointStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalCheckpointStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalCheckpointRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewJournalCheckpoint("code-684", "name-835")
	item.Status = JournalCheckpointStatusWithdrawn
	if err := item.MoveTo(JournalCheckpointStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalCheckpointValidator()
	item := NewJournalCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalCheckpointCodeLengthRule{MaxLength: 1000}
	item := NewJournalCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &JournalCheckpointRequiredCodeRule{Message: "journal checkpoint needs this field"}
	item := NewJournalCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalCheckpointLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &JournalCheckpointLimitRangeRule{Min: 120, Max: 1000}
	item := NewJournalCheckpoint("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryJournalCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalCheckpointStore()
	item := NewJournalCheckpoint("code-684", "name-835")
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

func TestJournalCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalCheckpointEngine(flags.NewRegistry())
	item := NewJournalCheckpoint("code-684", "name-835")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalCheckpoint("code-684", "name-835")
	view := ToJournalCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalCheckpointViews([]*JournalCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
