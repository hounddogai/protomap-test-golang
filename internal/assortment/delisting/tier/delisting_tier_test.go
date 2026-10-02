package tier

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingTierStartsInNew(t *testing.T) {
	item := NewDelistingTier("code-315", "name-624")
	if got, want := item.Status, DelistingTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingTierMovesToRunning(t *testing.T) {
	item := NewDelistingTier("code-315", "name-624")
	if err := item.MoveTo(DelistingTierStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingTierStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingTierRejectsMovesFromFailed(t *testing.T) {
	item := NewDelistingTier("code-315", "name-624")
	item.Status = DelistingTierStatusFailed
	if err := item.MoveTo(DelistingTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingTierEngine(flags.NewRegistry())
	item := NewDelistingTier("code-315", "name-624")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
