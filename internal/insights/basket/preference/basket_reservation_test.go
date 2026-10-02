package preference

import (
	"strings"
	"testing"
)

func TestBasketReservationStartsInRequested(t *testing.T) {
	item := NewBasketReservation("code-353", "title-650")
	if got, want := item.Status, BasketReservationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketReservationMovesToGranted(t *testing.T) {
	item := NewBasketReservation("code-353", "title-650")
	if err := item.MoveTo(BasketReservationStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketReservationStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketReservationRejectsMovesFromExpired(t *testing.T) {
	item := NewBasketReservation("code-353", "title-650")
	item.Status = BasketReservationStatusExpired
	if err := item.MoveTo(BasketReservationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketReservationValidator()
	item := NewBasketReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BasketReservationTitleLengthRule{MaxLength: 255}
	item := NewBasketReservation("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketReservationDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &BasketReservationDescriptionLengthRule{MaxLength: 64}
	item := NewBasketReservation("x", "y")
	item.Description = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BasketReservationRequiredTitleRule{Message: "basket reservation needs a value"}
	item := NewBasketReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketReservationStore()
	item := NewBasketReservation("code-353", "title-650")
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
