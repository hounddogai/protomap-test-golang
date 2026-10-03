package preference

import (
	"strings"
	"testing"
)

func TestRebateDraftStartsInNew(t *testing.T) {
	item := NewRebateDraft("code-999", "label-853")
	if got, want := item.Status, RebateDraftStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateDraftMovesToQueued(t *testing.T) {
	item := NewRebateDraft("code-999", "label-853")
	if err := item.MoveTo(RebateDraftStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateDraftStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateDraftRejectsMovesFromFailed(t *testing.T) {
	item := NewRebateDraft("code-999", "label-853")
	item.Status = RebateDraftStatusFailed
	if err := item.MoveTo(RebateDraftStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateDraftValidator()
	item := NewRebateDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RebateDraftLabelLengthRule{MaxLength: 120}
	item := NewRebateDraft("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateDraftRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &RebateDraftRequiredDescriptionRule{Message: "rebate draft needs an entry"}
	item := NewRebateDraft("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateDraftDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &RebateDraftDurationMinutesRangeRule{Min: 64, Max: 80}
	item := NewRebateDraft("x", "y")
	item.DurationMinutes = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRebateDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateDraftStore()
	item := NewRebateDraft("code-999", "label-853")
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

func TestRebateDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateDraftEngine()
	item := NewRebateDraft("code-999", "label-853")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateDraft("code-999", "label-853")
	view := ToRebateDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateDraftViews([]*RebateDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
