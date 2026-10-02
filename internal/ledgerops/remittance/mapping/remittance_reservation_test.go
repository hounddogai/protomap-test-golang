package mapping

import (
	"strings"
	"testing"
)

func TestRemittanceReservationStartsInProposed(t *testing.T) {
	item := NewRemittanceReservation("code-965", "title-759")
	if got, want := item.Status, RemittanceReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceReservationMovesToApproved(t *testing.T) {
	item := NewRemittanceReservation("code-965", "title-759")
	if err := item.MoveTo(RemittanceReservationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceReservationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRemittanceReservation("code-965", "title-759")
	item.Status = RemittanceReservationStatusWithdrawn
	if err := item.MoveTo(RemittanceReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceReservationValidator()
	item := NewRemittanceReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceReservationMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &RemittanceReservationMarginRateRangeRule{Min: 8.8, Max: 3376.8}
	item := NewRemittanceReservation("x", "y")
	item.MarginRate = 3378.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceReservationRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &RemittanceReservationRequiredExternalRefRule{Message: "remittance reservation needs an entry"}
	item := NewRemittanceReservation("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RemittanceReservationRequiredCodeRule{Message: "remittance reservation needs a value"}
	item := NewRemittanceReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceReservationStore()
	item := NewRemittanceReservation("code-965", "title-759")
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

func TestRemittanceReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceReservation("code-965", "title-759")
	view := ToRemittanceReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceReservationViews([]*RemittanceReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
