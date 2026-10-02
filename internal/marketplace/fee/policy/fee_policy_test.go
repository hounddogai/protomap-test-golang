package policy

import (
	"testing"
)

func TestFeePolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeePolicyEngine()
	item := NewFeePolicy("code-35", "name-938")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
