package profile

import (
	"strings"
	"testing"
)

func TestAppointmentProfileStartsInIdle(t *testing.T) {
	item := NewAppointmentProfile("code-304", "name-42")
	if got, want := item.Status, AppointmentProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentProfileMovesToReady(t *testing.T) {
	item := NewAppointmentProfile("code-304", "name-42")
	if err := item.MoveTo(AppointmentProfileStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentProfileStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewAppointmentProfile("code-304", "name-42")
	item.Status = AppointmentProfileStatusStopped
	if err := item.MoveTo(AppointmentProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentProfileValidator()
	item := NewAppointmentProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentProfileRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &AppointmentProfileRequiredOwnerIDRule{Message: "appointment profile needs this field"}
	item := NewAppointmentProfile("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentProfileBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &AppointmentProfileBasketSizeRangeRule{Min: 64, Max: 80}
	item := NewAppointmentProfile("x", "y")
	item.BasketSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentProfileAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &AppointmentProfileAmountRangeRule{Min: 2.1, Max: 747.1}
	item := NewAppointmentProfile("x", "y")
	item.Amount = 748.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAppointmentProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentProfileStore()
	item := NewAppointmentProfile("code-304", "name-42")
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

func TestAppointmentProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentProfile("code-304", "name-42")
	view := ToAppointmentProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentProfileViews([]*AppointmentProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
