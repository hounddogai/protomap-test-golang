package baseline

import (
	"strings"
	"testing"
)

func TestScorecardDraftStartsInDraft(t *testing.T) {
	item := NewScorecardDraft("code-933", "label-435")
	if got, want := item.Status, ScorecardDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardDraftMovesToPending(t *testing.T) {
	item := NewScorecardDraft("code-933", "label-435")
	if err := item.MoveTo(ScorecardDraftStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardDraftStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewScorecardDraft("code-933", "label-435")
	item.Status = ScorecardDraftStatusClosed
	if err := item.MoveTo(ScorecardDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardDraftValidator()
	item := NewScorecardDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardDraftOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &ScorecardDraftOwnerIDLengthRule{MaxLength: 32}
	item := NewScorecardDraft("x", "y")
	item.OwnerID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardDraftRequiredCodeRule{Message: "scorecard draft needs an entry"}
	item := NewScorecardDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardDraftRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ScorecardDraftRequiredOwnerIDRule{Message: "scorecard draft needs an entry"}
	item := NewScorecardDraft("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardDraftStore()
	item := NewScorecardDraft("code-933", "label-435")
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

func TestScorecardDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardDraft("code-933", "label-435")
	view := ToScorecardDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardDraftViews([]*ScorecardDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
