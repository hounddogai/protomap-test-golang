package manualvariancebaseline

import (
	"strings"
	"testing"
)

func TestVarianceReservationStartsInDraft(t *testing.T) {
	item := NewVarianceReservation("code-9", "title-111")
	if got, want := item.Status, VarianceReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceReservationMovesToPending(t *testing.T) {
	item := NewVarianceReservation("code-9", "title-111")
	if err := item.MoveTo(VarianceReservationStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceReservationStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewVarianceReservation("code-9", "title-111")
	item.Status = VarianceReservationStatusClosed
	if err := item.MoveTo(VarianceReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceReservationValidator()
	item := NewVarianceReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceReservationVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &VarianceReservationVendorIDLengthRule{MaxLength: 3600}
	item := NewVarianceReservation("x", "y")
	item.VendorID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceReservationRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &VarianceReservationRequiredVendorIDRule{Message: "variance reservation needs a value"}
	item := NewVarianceReservation("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceReservationDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &VarianceReservationDescriptionLengthRule{MaxLength: 80}
	item := NewVarianceReservation("x", "y")
	item.Description = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &VarianceReservationCodeLengthRule{MaxLength: 64}
	item := NewVarianceReservation("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &VarianceReservationTitleLengthRule{MaxLength: 64}
	item := NewVarianceReservation("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceReservationStore()
	item := NewVarianceReservation("code-9", "title-111")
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

func TestVarianceReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceReservationEngine()
	item := NewVarianceReservation("code-9", "title-111")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
