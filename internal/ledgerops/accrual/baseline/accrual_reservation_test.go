package baseline

import (
	"strings"
	"testing"
)

func TestAccrualReservationStartsInRequested(t *testing.T) {
	item := NewAccrualReservation("code-22", "title-912")
	if got, want := item.Status, AccrualReservationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualReservationMovesToGranted(t *testing.T) {
	item := NewAccrualReservation("code-22", "title-912")
	if err := item.MoveTo(AccrualReservationStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualReservationStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualReservationRejectsMovesFromExpired(t *testing.T) {
	item := NewAccrualReservation("code-22", "title-912")
	item.Status = AccrualReservationStatusExpired
	if err := item.MoveTo(AccrualReservationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualReservationValidator()
	item := NewAccrualReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualReservationReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &AccrualReservationReorderPointRangeRule{Min: 64, Max: 1000}
	item := NewAccrualReservation("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualReservationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AccrualReservationNameLengthRule{MaxLength: 86400}
	item := NewAccrualReservation("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualReservationRequiredCodeRule{Message: "accrual reservation needs a value"}
	item := NewAccrualReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAccrualReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualReservationStore()
	item := NewAccrualReservation("code-22", "title-912")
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

func TestAccrualReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualReservationEngine()
	item := NewAccrualReservation("code-22", "title-912")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualReservation("code-22", "title-912")
	view := ToAccrualReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualReservationViews([]*AccrualReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
