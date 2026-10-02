package plan

import (
	"testing"
)

func TestLocalizationPolicyStartsInOpen(t *testing.T) {
	item := NewLocalizationPolicy("code-425", "label-655")
	if got, want := item.Status, LocalizationPolicyStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationPolicyMovesToResolved(t *testing.T) {
	item := NewLocalizationPolicy("code-425", "label-655")
	if err := item.MoveTo(LocalizationPolicyStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationPolicyStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationPolicyRejectsMovesFromArchived(t *testing.T) {
	item := NewLocalizationPolicy("code-425", "label-655")
	item.Status = LocalizationPolicyStatusArchived
	if err := item.MoveTo(LocalizationPolicyStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}
