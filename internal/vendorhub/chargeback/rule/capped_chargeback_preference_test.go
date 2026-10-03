package rule

import (
	"testing"
)

func TestCappedChargebackPreferenceStartsInOpen(t *testing.T) {
	item := NewCappedChargebackPreference("code-604", "label-977")
	if got, want := item.Status, CappedChargebackPreferenceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedChargebackPreferenceMovesToResolved(t *testing.T) {
	item := NewCappedChargebackPreference("code-604", "label-977")
	if err := item.MoveTo(CappedChargebackPreferenceStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedChargebackPreferenceStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedChargebackPreferenceRejectsMovesFromArchived(t *testing.T) {
	item := NewCappedChargebackPreference("code-604", "label-977")
	item.Status = CappedChargebackPreferenceStatusArchived
	if err := item.MoveTo(CappedChargebackPreferenceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedChargebackPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedChargebackPreferenceEngine()
	item := NewCappedChargebackPreference("code-604", "label-977")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
