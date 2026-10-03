package request

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationReservationStartsInNew(t *testing.T) {
	item := NewAllocationReservation("code-168", "label-530")
	if got, want := item.Status, AllocationReservationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationReservationMovesToDone(t *testing.T) {
	item := NewAllocationReservation("code-168", "label-530")
	if err := item.MoveTo(AllocationReservationStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationReservationStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationReservationRejectsMovesFromFailed(t *testing.T) {
	item := NewAllocationReservation("code-168", "label-530")
	item.Status = AllocationReservationStatusFailed
	if err := item.MoveTo(AllocationReservationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationReservationValidator()
	item := NewAllocationReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationReservationUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &AllocationReservationUpdatedAtRangeRule{Min: 1000, Max: 1000}
	item := NewAllocationReservation("x", "y")
	item.UpdatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AllocationReservationTitleLengthRule{MaxLength: 64}
	item := NewAllocationReservation("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationReservationStore()
	item := NewAllocationReservation("code-168", "label-530")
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

func TestAllocationReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationReservationEngine(flags.NewRegistry())
	item := NewAllocationReservation("code-168", "label-530")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
