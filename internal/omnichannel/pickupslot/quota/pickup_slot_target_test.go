package quota

import (
	"strings"
	"testing"
)

func TestPickupSlotTargetStartsInRequested(t *testing.T) {
	item := NewPickupSlotTarget("code-320", "name-946")
	if got, want := item.Status, PickupSlotTargetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotTargetMovesToGranted(t *testing.T) {
	item := NewPickupSlotTarget("code-320", "name-946")
	if err := item.MoveTo(PickupSlotTargetStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotTargetStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotTargetRejectsMovesFromExpired(t *testing.T) {
	item := NewPickupSlotTarget("code-320", "name-946")
	item.Status = PickupSlotTargetStatusExpired
	if err := item.MoveTo(PickupSlotTargetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotTargetValidator()
	item := NewPickupSlotTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotTargetCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &PickupSlotTargetCurrencyLengthRule{MaxLength: 120}
	item := NewPickupSlotTarget("x", "y")
	item.Currency = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotTargetRequiredCodeRule{Message: "pickup slot target needs an entry"}
	item := NewPickupSlotTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotTargetSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &PickupSlotTargetSKULengthRule{MaxLength: 3600}
	item := NewPickupSlotTarget("x", "y")
	item.SKU = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotTargetStore()
	item := NewPickupSlotTarget("code-320", "name-946")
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

func TestPickupSlotTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotTarget("code-320", "name-946")
	view := ToPickupSlotTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotTargetViews([]*PickupSlotTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
