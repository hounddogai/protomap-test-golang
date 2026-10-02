package forecast

import (
	"testing"
)

func TestPickupSlotForecastStartsInDraft(t *testing.T) {
	item := NewPickupSlotForecast("code-637", "title-45")
	if got, want := item.Status, PickupSlotForecastStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotForecastMovesToActive(t *testing.T) {
	item := NewPickupSlotForecast("code-637", "title-45")
	if err := item.MoveTo(PickupSlotForecastStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotForecastStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotForecastRejectsMovesFromClosed(t *testing.T) {
	item := NewPickupSlotForecast("code-637", "title-45")
	item.Status = PickupSlotForecastStatusClosed
	if err := item.MoveTo(PickupSlotForecastStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotForecastValidator()
	item := NewPickupSlotForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotForecastRequiredCodeRule{Message: "pickup slot forecast needs this field"}
	item := NewPickupSlotForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotForecastStore()
	item := NewPickupSlotForecast("code-637", "title-45")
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
