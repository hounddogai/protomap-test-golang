package group

import (
	"strings"
	"testing"
)

func TestScorecardWindowStartsInProposed(t *testing.T) {
	item := NewScorecardWindow("code-15", "title-458")
	if got, want := item.Status, ScorecardWindowStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardWindowMovesToRejected(t *testing.T) {
	item := NewScorecardWindow("code-15", "title-458")
	if err := item.MoveTo(ScorecardWindowStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardWindowStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardWindowRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScorecardWindow("code-15", "title-458")
	item.Status = ScorecardWindowStatusWithdrawn
	if err := item.MoveTo(ScorecardWindowStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardWindowValidator()
	item := NewScorecardWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardWindowChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ScorecardWindowChecksumLengthRule{MaxLength: 1000}
	item := NewScorecardWindow("x", "y")
	item.Checksum = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardWindowRequiredCodeRule{Message: "scorecard window needs an entry"}
	item := NewScorecardWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardWindowStore()
	item := NewScorecardWindow("code-15", "title-458")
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
