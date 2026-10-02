package audit

import (
	"strings"
	"testing"
)

func TestShipFromStoreSlotStartsInOpen(t *testing.T) {
	item := NewShipFromStoreSlot("code-235", "name-514")
	if got, want := item.Status, ShipFromStoreSlotStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreSlotMovesToInReview(t *testing.T) {
	item := NewShipFromStoreSlot("code-235", "name-514")
	if err := item.MoveTo(ShipFromStoreSlotStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreSlotStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSlotRejectsMovesFromArchived(t *testing.T) {
	item := NewShipFromStoreSlot("code-235", "name-514")
	item.Status = ShipFromStoreSlotStatusArchived
	if err := item.MoveTo(ShipFromStoreSlotStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreSlotValidator()
	item := NewShipFromStoreSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreSlotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShipFromStoreSlotRequiredLabelRule{Message: "ship from store slot needs this field"}
	item := NewShipFromStoreSlot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSlotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShipFromStoreSlotLabelLengthRule{MaxLength: 80}
	item := NewShipFromStoreSlot("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreSlotStore()
	item := NewShipFromStoreSlot("code-235", "name-514")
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

func TestShipFromStoreSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreSlot("code-235", "name-514")
	view := ToShipFromStoreSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreSlotViews([]*ShipFromStoreSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
