package rollup

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionRollupStartsInRequested(t *testing.T) {
	item := NewAttributionRollup("code-882", "title-404")
	if got, want := item.Status, AttributionRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionRollupMovesToGranted(t *testing.T) {
	item := NewAttributionRollup("code-882", "title-404")
	if err := item.MoveTo(AttributionRollupStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionRollupStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewAttributionRollup("code-882", "title-404")
	item.Status = AttributionRollupStatusExpired
	if err := item.MoveTo(AttributionRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionRollupEngine(flags.NewRegistry())
	item := NewAttributionRollup("code-882", "title-404")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
