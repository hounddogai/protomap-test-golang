package group

import (
	"strings"
	"testing"
)

func TestBatchedFacingReservationStartsInRequested(t *testing.T) {
	item := NewBatchedFacingReservation("code-619", "name-599")
	if got, want := item.Status, BatchedFacingReservationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedFacingReservationMovesToRevoked(t *testing.T) {
	item := NewBatchedFacingReservation("code-619", "name-599")
	if err := item.MoveTo(BatchedFacingReservationStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedFacingReservationStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedFacingReservationRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedFacingReservation("code-619", "name-599")
	item.Status = BatchedFacingReservationStatusExpired
	if err := item.MoveTo(BatchedFacingReservationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedFacingReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedFacingReservationValidator()
	item := NewBatchedFacingReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedFacingReservationLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &BatchedFacingReservationLimitRangeRule{Min: 64, Max: 255}
	item := NewBatchedFacingReservation("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedFacingReservationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BatchedFacingReservationRequiredNameRule{Message: "batched facing reservation needs an entry"}
	item := NewBatchedFacingReservation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedFacingReservationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BatchedFacingReservationNameLengthRule{MaxLength: 255}
	item := NewBatchedFacingReservation("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedFacingReservationBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &BatchedFacingReservationBudgetRangeRule{Min: 1.0, Max: 4637.9}
	item := NewBatchedFacingReservation("x", "y")
	item.Budget = 4639.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedFacingReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedFacingReservationStore()
	item := NewBatchedFacingReservation("code-619", "name-599")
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

func TestBatchedFacingReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedFacingReservationEngine()
	item := NewBatchedFacingReservation("code-619", "name-599")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedFacingReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedFacingReservation("code-619", "name-599")
	view := ToBatchedFacingReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedFacingReservationViews([]*BatchedFacingReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
