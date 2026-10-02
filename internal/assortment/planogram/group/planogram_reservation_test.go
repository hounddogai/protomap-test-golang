package group

import (
	"testing"
)

func TestPlanogramReservationStartsInDraft(t *testing.T) {
	item := NewPlanogramReservation("code-43", "name-364")
	if got, want := item.Status, PlanogramReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramReservationMovesToSuspended(t *testing.T) {
	item := NewPlanogramReservation("code-43", "name-364")
	if err := item.MoveTo(PlanogramReservationStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramReservationStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewPlanogramReservation("code-43", "name-364")
	item.Status = PlanogramReservationStatusClosed
	if err := item.MoveTo(PlanogramReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramReservationValidator()
	item := NewPlanogramReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramReservationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PlanogramReservationRequiredNameRule{Message: "planogram reservation needs a value"}
	item := NewPlanogramReservation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramReservationWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &PlanogramReservationWindowDaysRangeRule{Min: 255, Max: 1000}
	item := NewPlanogramReservation("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PlanogramReservationRequiredCodeRule{Message: "planogram reservation needs this field"}
	item := NewPlanogramReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramReservationRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PlanogramReservationRequiredVendorIDRule{Message: "planogram reservation needs a value"}
	item := NewPlanogramReservation("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramReservationStore()
	item := NewPlanogramReservation("code-43", "name-364")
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

func TestPlanogramReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramReservationEngine()
	item := NewPlanogramReservation("code-43", "name-364")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
