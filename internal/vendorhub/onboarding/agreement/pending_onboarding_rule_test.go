package agreement

import (
	"testing"
)

func TestPendingOnboardingRuleStartsInIdle(t *testing.T) {
	item := NewPendingOnboardingRule("code-351", "title-98")
	if got, want := item.Status, PendingOnboardingRuleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingOnboardingRuleMovesToWarming(t *testing.T) {
	item := NewPendingOnboardingRule("code-351", "title-98")
	if err := item.MoveTo(PendingOnboardingRuleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingOnboardingRuleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingOnboardingRuleRejectsMovesFromStopped(t *testing.T) {
	item := NewPendingOnboardingRule("code-351", "title-98")
	item.Status = PendingOnboardingRuleStatusStopped
	if err := item.MoveTo(PendingOnboardingRuleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPendingOnboardingRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingOnboardingRuleStore()
	item := NewPendingOnboardingRule("code-351", "title-98")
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

func TestPendingOnboardingRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingOnboardingRuleEngine()
	item := NewPendingOnboardingRule("code-351", "title-98")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
