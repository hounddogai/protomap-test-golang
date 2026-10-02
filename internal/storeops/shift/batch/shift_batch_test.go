package batch

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftBatchStartsInOpen(t *testing.T) {
	item := NewShiftBatch("code-947", "label-368")
	if got, want := item.Status, ShiftBatchStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftBatchMovesToInReview(t *testing.T) {
	item := NewShiftBatch("code-947", "label-368")
	if err := item.MoveTo(ShiftBatchStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftBatchStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftBatchRejectsMovesFromArchived(t *testing.T) {
	item := NewShiftBatch("code-947", "label-368")
	item.Status = ShiftBatchStatusArchived
	if err := item.MoveTo(ShiftBatchStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftBatchEngine(flags.NewRegistry())
	item := NewShiftBatch("code-947", "label-368")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
