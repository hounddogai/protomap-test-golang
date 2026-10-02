package manifest

import (
	"testing"
)

func TestAttributionPolicyStartsInDraft(t *testing.T) {
	item := NewAttributionPolicy("code-699", "label-20")
	if got, want := item.Status, AttributionPolicyStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionPolicyMovesToActive(t *testing.T) {
	item := NewAttributionPolicy("code-699", "label-20")
	if err := item.MoveTo(AttributionPolicyStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionPolicyStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionPolicyRejectsMovesFromClosed(t *testing.T) {
	item := NewAttributionPolicy("code-699", "label-20")
	item.Status = AttributionPolicyStatusClosed
	if err := item.MoveTo(AttributionPolicyStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}
