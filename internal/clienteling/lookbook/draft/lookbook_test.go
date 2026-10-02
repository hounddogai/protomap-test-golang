package draft

import (
	"testing"
)

func TestLookbookPolicyStartsInPlanned(t *testing.T) {
	item := NewLookbookPolicy("code-478", "name-455")
	if got, want := item.Status, LookbookPolicyStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookPolicyMovesToInProgress(t *testing.T) {
	item := NewLookbookPolicy("code-478", "name-455")
	if err := item.MoveTo(LookbookPolicyStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookPolicyStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookPolicyRejectsMovesFromCancelled(t *testing.T) {
	item := NewLookbookPolicy("code-478", "name-455")
	item.Status = LookbookPolicyStatusCancelled
	if err := item.MoveTo(LookbookPolicyStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}
