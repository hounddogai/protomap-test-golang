package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOnboardingAuditStartsInCreated(t *testing.T) {
	item := NewOnboardingAudit("code-397", "label-438")
	if got, want := item.Status, OnboardingAuditStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingAuditMovesToValidated(t *testing.T) {
	item := NewOnboardingAudit("code-397", "label-438")
	if err := item.MoveTo(OnboardingAuditStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingAuditStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingAuditRejectsMovesFromRetired(t *testing.T) {
	item := NewOnboardingAudit("code-397", "label-438")
	item.Status = OnboardingAuditStatusRetired
	if err := item.MoveTo(OnboardingAuditStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingAuditEngine(flags.NewRegistry())
	item := NewOnboardingAudit("code-397", "label-438")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingAudit("code-397", "label-438")
	view := ToOnboardingAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingAuditViews([]*OnboardingAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
