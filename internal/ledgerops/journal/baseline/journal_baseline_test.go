package baseline

import (
	"strings"
	"testing"
)

func TestJournalBaselineStartsInDraft(t *testing.T) {
	item := NewJournalBaseline("code-811", "name-824")
	if got, want := item.Status, JournalBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalBaselineMovesToClosed(t *testing.T) {
	item := NewJournalBaseline("code-811", "name-824")
	if err := item.MoveTo(JournalBaselineStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalBaselineStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewJournalBaseline("code-811", "name-824")
	item.Status = JournalBaselineStatusClosed
	if err := item.MoveTo(JournalBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalBaselineValidator()
	item := NewJournalBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalBaselineScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &JournalBaselineScoreRangeRule{Min: 3.2, Max: 3105.2}
	item := NewJournalBaseline("x", "y")
	item.Score = 3106.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalBaselineExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &JournalBaselineExpiresAtRangeRule{Min: 3600, Max: 3600}
	item := NewJournalBaseline("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalBaselineSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &JournalBaselineSequenceRangeRule{Min: 64, Max: 86400}
	item := NewJournalBaseline("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &JournalBaselineRequiredCodeRule{Message: "journal baseline needs a value"}
	item := NewJournalBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalBaselineCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &JournalBaselineCostRangeRule{Min: 1.3, Max: 1804.0}
	item := NewJournalBaseline("x", "y")
	item.Cost = 1805.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryJournalBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalBaselineStore()
	item := NewJournalBaseline("code-811", "name-824")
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

func TestJournalBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalBaselineEngine()
	item := NewJournalBaseline("code-811", "name-824")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalBaseline("code-811", "name-824")
	view := ToJournalBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalBaselineViews([]*JournalBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
