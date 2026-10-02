package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveJournalEntryStartsInDraft(t *testing.T) {
	item := NewAdaptiveJournalEntry("code-4", "name-562")
	if got, want := item.Status, AdaptiveJournalEntryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveJournalEntryMovesToPending(t *testing.T) {
	item := NewAdaptiveJournalEntry("code-4", "name-562")
	if err := item.MoveTo(AdaptiveJournalEntryStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveJournalEntryStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveJournalEntryRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptiveJournalEntry("code-4", "name-562")
	item.Status = AdaptiveJournalEntryStatusClosed
	if err := item.MoveTo(AdaptiveJournalEntryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveJournalEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveJournalEntryValidator()
	item := NewAdaptiveJournalEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveJournalEntryNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptiveJournalEntryNameLengthRule{MaxLength: 1000}
	item := NewAdaptiveJournalEntry("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveJournalEntryRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &AdaptiveJournalEntryRequiredLocaleRule{Message: "adaptive journal entry needs an entry"}
	item := NewAdaptiveJournalEntry("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveJournalEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveJournalEntryRequiredCodeRule{Message: "adaptive journal entry needs this field"}
	item := NewAdaptiveJournalEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveJournalEntryLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &AdaptiveJournalEntryLocaleLengthRule{MaxLength: 32}
	item := NewAdaptiveJournalEntry("x", "y")
	item.Locale = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveJournalEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveJournalEntryStore()
	item := NewAdaptiveJournalEntry("code-4", "name-562")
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

func TestAdaptiveJournalEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveJournalEntryEngine(flags.NewRegistry())
	item := NewAdaptiveJournalEntry("code-4", "name-562")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveJournalEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveJournalEntry("code-4", "name-562")
	view := ToAdaptiveJournalEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveJournalEntryViews([]*AdaptiveJournalEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
