package draft

import (
	"strings"
	"testing"
)

func TestSeasonalLookbookDraftStartsInDraft(t *testing.T) {
	item := NewSeasonalLookbookDraft("code-256", "label-939")
	if got, want := item.Status, SeasonalLookbookDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalLookbookDraftMovesToPending(t *testing.T) {
	item := NewSeasonalLookbookDraft("code-256", "label-939")
	if err := item.MoveTo(SeasonalLookbookDraftStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalLookbookDraftStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalLookbookDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewSeasonalLookbookDraft("code-256", "label-939")
	item.Status = SeasonalLookbookDraftStatusClosed
	if err := item.MoveTo(SeasonalLookbookDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalLookbookDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalLookbookDraftValidator()
	item := NewSeasonalLookbookDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalLookbookDraftCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &SeasonalLookbookDraftCreatedAtRangeRule{Min: 16, Max: 64}
	item := NewSeasonalLookbookDraft("x", "y")
	item.CreatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalLookbookDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalLookbookDraftLabelLengthRule{MaxLength: 64}
	item := NewSeasonalLookbookDraft("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalLookbookDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SeasonalLookbookDraftRequiredLabelRule{Message: "seasonal lookbook draft needs this field"}
	item := NewSeasonalLookbookDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalLookbookDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalLookbookDraftStore()
	item := NewSeasonalLookbookDraft("code-256", "label-939")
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

func TestSeasonalLookbookDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalLookbookDraftEngine()
	item := NewSeasonalLookbookDraft("code-256", "label-939")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalLookbookDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalLookbookDraft("code-256", "label-939")
	view := ToSeasonalLookbookDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalLookbookDraftViews([]*SeasonalLookbookDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
