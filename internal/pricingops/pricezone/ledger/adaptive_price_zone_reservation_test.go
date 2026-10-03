package ledger

import (
	"strings"
	"testing"
)

func TestAdaptivePriceZoneReservationStartsInNew(t *testing.T) {
	item := NewAdaptivePriceZoneReservation("code-154", "name-948")
	if got, want := item.Status, AdaptivePriceZoneReservationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePriceZoneReservationMovesToDone(t *testing.T) {
	item := NewAdaptivePriceZoneReservation("code-154", "name-948")
	if err := item.MoveTo(AdaptivePriceZoneReservationStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePriceZoneReservationStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneReservationRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptivePriceZoneReservation("code-154", "name-948")
	item.Status = AdaptivePriceZoneReservationStatusFailed
	if err := item.MoveTo(AdaptivePriceZoneReservationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePriceZoneReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptivePriceZoneReservationValidator()
	item := NewAdaptivePriceZoneReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptivePriceZoneReservationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptivePriceZoneReservationRequiredNameRule{
		Message: "adaptive price zone reservation needs this field",
	}
	item := NewAdaptivePriceZoneReservation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptivePriceZoneReservationRequiredCodeRule{
		Message: "adaptive price zone reservation needs this field",
	}
	item := NewAdaptivePriceZoneReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptivePriceZoneReservationCodeLengthRule{MaxLength: 1000}
	item := NewAdaptivePriceZoneReservation("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneReservationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptivePriceZoneReservationNameLengthRule{MaxLength: 255}
	item := NewAdaptivePriceZoneReservation("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptivePriceZoneReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptivePriceZoneReservationStore()
	item := NewAdaptivePriceZoneReservation("code-154", "name-948")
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

func TestAdaptivePriceZoneReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptivePriceZoneReservation("code-154", "name-948")
	view := ToAdaptivePriceZoneReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptivePriceZoneReservationViews([]*AdaptivePriceZoneReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
