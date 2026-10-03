package agreement

import (
	"testing"
)

func TestOnboardingAgreementStartsInNew(t *testing.T) {
	item := NewOnboardingAgreement("code-678", "title-905")
	if got, want := item.Status, OnboardingAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingAgreementMovesToQueued(t *testing.T) {
	item := NewOnboardingAgreement("code-678", "title-905")
	if err := item.MoveTo(OnboardingAgreementStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingAgreementStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewOnboardingAgreement("code-678", "title-905")
	item.Status = OnboardingAgreementStatusFailed
	if err := item.MoveTo(OnboardingAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryOnboardingAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingAgreementStore()
	item := NewOnboardingAgreement("code-678", "title-905")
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

func TestOnboardingAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingAgreementEngine()
	item := NewOnboardingAgreement("code-678", "title-905")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
