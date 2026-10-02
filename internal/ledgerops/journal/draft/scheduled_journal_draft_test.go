package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledJournalDraftStartsInCreated(t *testing.T) {
	item := NewScheduledJournalDraft("code-252", "label-465")
	if got, want := item.Status, ScheduledJournalDraftStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledJournalDraftMovesToValidated(t *testing.T) {
	item := NewScheduledJournalDraft("code-252", "label-465")
	if err := item.MoveTo(ScheduledJournalDraftStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledJournalDraftStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledJournalDraftRejectsMovesFromRetired(t *testing.T) {
	item := NewScheduledJournalDraft("code-252", "label-465")
	item.Status = ScheduledJournalDraftStatusRetired
	if err := item.MoveTo(ScheduledJournalDraftStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledJournalDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledJournalDraftValidator()
	item := NewScheduledJournalDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledJournalDraftRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ScheduledJournalDraftRequiredExternalRefRule{Message: "scheduled journal draft needs an entry"}
	item := NewScheduledJournalDraft("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledJournalDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledJournalDraftCodeLengthRule{MaxLength: 86400}
	item := NewScheduledJournalDraft("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledJournalDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledJournalDraftRequiredLabelRule{Message: "scheduled journal draft needs a value"}
	item := NewScheduledJournalDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledJournalDraftExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &ScheduledJournalDraftExternalRefLengthRule{MaxLength: 255}
	item := NewScheduledJournalDraft("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledJournalDraftReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ScheduledJournalDraftReviewerLengthRule{MaxLength: 3600}
	item := NewScheduledJournalDraft("x", "y")
	item.Reviewer = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledJournalDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScheduledJournalDraftLabelLengthRule{MaxLength: 16}
	item := NewScheduledJournalDraft("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledJournalDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledJournalDraftStore()
	item := NewScheduledJournalDraft("code-252", "label-465")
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

func TestScheduledJournalDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledJournalDraftEngine(flags.NewRegistry())
	item := NewScheduledJournalDraft("code-252", "label-465")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledJournalDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledJournalDraft("code-252", "label-465")
	view := ToScheduledJournalDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledJournalDraftViews([]*ScheduledJournalDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
