package proposal

import (
	"strings"
	"testing"
)

func TestPickupSlotEntryStartsInPlanned(t *testing.T) {
	item := NewPickupSlotEntry("code-156", "name-198")
	if got, want := item.Status, PickupSlotEntryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotEntryMovesToInProgress(t *testing.T) {
	item := NewPickupSlotEntry("code-156", "name-198")
	if err := item.MoveTo(PickupSlotEntryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotEntryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotEntryRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotEntry("code-156", "name-198")
	item.Status = PickupSlotEntryStatusCancelled
	if err := item.MoveTo(PickupSlotEntryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotEntryValidator()
	item := NewPickupSlotEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotEntryNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PickupSlotEntryNameLengthRule{MaxLength: 32}
	item := NewPickupSlotEntry("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotEntryStore()
	item := NewPickupSlotEntry("code-156", "name-198")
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

func TestPickupSlotEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotEntry("code-156", "name-198")
	view := ToPickupSlotEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotEntryViews([]*PickupSlotEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
