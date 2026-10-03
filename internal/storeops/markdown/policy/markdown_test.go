package policy

import (
	"testing"
)

func TestMarkdownPolicyStartsInPlanned(t *testing.T) {
	item := NewMarkdownPolicy("code-702", "name-205")
	if got, want := item.Status, MarkdownPolicyStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownPolicyMovesToScheduled(t *testing.T) {
	item := NewMarkdownPolicy("code-702", "name-205")
	if err := item.MoveTo(MarkdownPolicyStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownPolicyStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownPolicyRejectsMovesFromCancelled(t *testing.T) {
	item := NewMarkdownPolicy("code-702", "name-205")
	item.Status = MarkdownPolicyStatusCancelled
	if err := item.MoveTo(MarkdownPolicyStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}
