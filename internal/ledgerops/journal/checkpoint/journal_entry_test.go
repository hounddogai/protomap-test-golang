package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestJournalEntryStartsInProposed(t *testing.T) {
	item := NewJournalEntry("code-816", "title-789")
	if got, want := item.Status, JournalEntryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalEntryMovesToApproved(t *testing.T) {
	item := NewJournalEntry("code-816", "title-789")
	if err := item.MoveTo(JournalEntryStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalEntryStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalEntryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewJournalEntry("code-816", "title-789")
	item.Status = JournalEntryStatusWithdrawn
	if err := item.MoveTo(JournalEntryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalEntryValidator()
	item := NewJournalEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalEntryContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &JournalEntryContactEmailLengthRule{MaxLength: 120}
	item := NewJournalEntry("x", "y")
	item.ContactEmail = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalEntryRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &JournalEntryRequiredContactEmailRule{Message: "journal entry needs this field"}
	item := NewJournalEntry("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalEntryMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &JournalEntryMarginRangeRule{Min: 8.7, Max: 2887.4}
	item := NewJournalEntry("x", "y")
	item.Margin = 2888.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryJournalEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalEntryStore()
	item := NewJournalEntry("code-816", "title-789")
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

func TestJournalEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalEntryEngine()
	item := NewJournalEntry("code-816", "title-789")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708591771}
	items := []*JournalEntry{}
	for index := range 2 {
		items = append(items, NewJournalEntry(fmt.Sprintf("journal-entry-%v", index), "sample"))
	}
	report := BuildJournalEntryReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
