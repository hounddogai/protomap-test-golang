package request

import (
	"testing"
)

func TestForecastRunPolicyStartsInOpen(t *testing.T) {
	item := NewForecastRunPolicy("code-118", "name-564")
	if got, want := item.Status, ForecastRunPolicyStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunPolicyMovesToInReview(t *testing.T) {
	item := NewForecastRunPolicy("code-118", "name-564")
	if err := item.MoveTo(ForecastRunPolicyStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunPolicyStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunPolicyRejectsMovesFromArchived(t *testing.T) {
	item := NewForecastRunPolicy("code-118", "name-564")
	item.Status = ForecastRunPolicyStatusArchived
	if err := item.MoveTo(ForecastRunPolicyStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}
