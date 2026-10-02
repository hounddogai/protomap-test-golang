package manifest

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeRecordStartsInCreated(t *testing.T) {
	item := NewDisputeRecord("code-466", "name-384")
	if got, want := item.Status, DisputeRecordStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeRecordMovesToValidated(t *testing.T) {
	item := NewDisputeRecord("code-466", "name-384")
	if err := item.MoveTo(DisputeRecordStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeRecordStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeRecordRejectsMovesFromRetired(t *testing.T) {
	item := NewDisputeRecord("code-466", "name-384")
	item.Status = DisputeRecordStatusRetired
	if err := item.MoveTo(DisputeRecordStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeRecordEngine(flags.NewRegistry())
	item := NewDisputeRecord("code-466", "name-384")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
