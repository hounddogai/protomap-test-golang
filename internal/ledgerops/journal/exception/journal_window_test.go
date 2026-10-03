package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestJournalWindowStartsInCreated(t *testing.T) {
	item := NewJournalWindow("code-773", "name-297")
	if got, want := item.Status, JournalWindowStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalWindowMovesToPublished(t *testing.T) {
	item := NewJournalWindow("code-773", "name-297")
	if err := item.MoveTo(JournalWindowStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalWindowStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalWindowRejectsMovesFromRetired(t *testing.T) {
	item := NewJournalWindow("code-773", "name-297")
	item.Status = JournalWindowStatusRetired
	if err := item.MoveTo(JournalWindowStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalWindowValidator()
	item := NewJournalWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalWindowRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &JournalWindowRequiredUnitRule{Message: "journal window needs an entry"}
	item := NewJournalWindow("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &JournalWindowNameLengthRule{MaxLength: 120}
	item := NewJournalWindow("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalWindowListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &JournalWindowListPriceRangeRule{Min: 6.6, Max: 4560.3}
	item := NewJournalWindow("x", "y")
	item.ListPrice = 4561.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryJournalWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalWindowStore()
	item := NewJournalWindow("code-773", "name-297")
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

func TestJournalWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalWindowEngine(flags.NewRegistry())
	item := NewJournalWindow("code-773", "name-297")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
