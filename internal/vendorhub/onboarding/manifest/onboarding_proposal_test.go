package manifest

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOnboardingProposalStartsInPlanned(t *testing.T) {
	item := NewOnboardingProposal("code-447", "label-508")
	if got, want := item.Status, OnboardingProposalStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingProposalMovesToCancelled(t *testing.T) {
	item := NewOnboardingProposal("code-447", "label-508")
	if err := item.MoveTo(OnboardingProposalStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingProposalStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingProposalRejectsMovesFromCancelled(t *testing.T) {
	item := NewOnboardingProposal("code-447", "label-508")
	item.Status = OnboardingProposalStatusCancelled
	if err := item.MoveTo(OnboardingProposalStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingProposalEngine(flags.NewRegistry())
	item := NewOnboardingProposal("code-447", "label-508")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
