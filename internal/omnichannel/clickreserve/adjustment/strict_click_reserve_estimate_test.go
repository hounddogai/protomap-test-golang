package adjustment

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictClickReserveEstimateStartsInOpen(t *testing.T) {
	item := NewStrictClickReserveEstimate("code-36", "name-135")
	if got, want := item.Status, StrictClickReserveEstimateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictClickReserveEstimateMovesToArchived(t *testing.T) {
	item := NewStrictClickReserveEstimate("code-36", "name-135")
	if err := item.MoveTo(StrictClickReserveEstimateStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictClickReserveEstimateStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictClickReserveEstimateRejectsMovesFromArchived(t *testing.T) {
	item := NewStrictClickReserveEstimate("code-36", "name-135")
	item.Status = StrictClickReserveEstimateStatusArchived
	if err := item.MoveTo(StrictClickReserveEstimateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictClickReserveEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictClickReserveEstimateEngine(flags.NewRegistry())
	item := NewStrictClickReserveEstimate("code-36", "name-135")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
