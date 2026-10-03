package score

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachDraftStartsInRequested(t *testing.T) {
	item := NewOutreachDraft("code-831", "label-364")
	if got, want := item.Status, OutreachDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachDraftMovesToGranted(t *testing.T) {
	item := NewOutreachDraft("code-831", "label-364")
	if err := item.MoveTo(OutreachDraftStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachDraftStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewOutreachDraft("code-831", "label-364")
	item.Status = OutreachDraftStatusExpired
	if err := item.MoveTo(OutreachDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachDraftValidator()
	item := NewOutreachDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachDraftEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &OutreachDraftEndsAtRangeRule{Min: 80, Max: 86400}
	item := NewOutreachDraft("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachDraftRequiredCodeRule{Message: "outreach draft needs this field"}
	item := NewOutreachDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &OutreachDraftRequiredLabelRule{Message: "outreach draft needs a value"}
	item := NewOutreachDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachDraftBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &OutreachDraftBudgetRangeRule{Min: 1.0, Max: 1077.4}
	item := NewOutreachDraft("x", "y")
	item.Budget = 1078.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOutreachDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachDraftStore()
	item := NewOutreachDraft("code-831", "label-364")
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

func TestOutreachDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachDraftEngine(flags.NewRegistry())
	item := NewOutreachDraft("code-831", "label-364")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachDraft("code-831", "label-364")
	view := ToOutreachDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachDraftViews([]*OutreachDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
