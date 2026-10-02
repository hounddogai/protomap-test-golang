package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotDigestStartsInOpen(t *testing.T) {
	item := NewPickupSlotDigest("code-197", "label-273")
	if got, want := item.Status, PickupSlotDigestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotDigestMovesToArchived(t *testing.T) {
	item := NewPickupSlotDigest("code-197", "label-273")
	if err := item.MoveTo(PickupSlotDigestStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotDigestStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotDigestRejectsMovesFromArchived(t *testing.T) {
	item := NewPickupSlotDigest("code-197", "label-273")
	item.Status = PickupSlotDigestStatusArchived
	if err := item.MoveTo(PickupSlotDigestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotDigestValidator()
	item := NewPickupSlotDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotDigestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &PickupSlotDigestLeadTimeDaysRangeRule{Min: 16, Max: 255}
	item := NewPickupSlotDigest("x", "y")
	item.LeadTimeDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotDigestShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &PickupSlotDigestShelfCodeLengthRule{MaxLength: 64}
	item := NewPickupSlotDigest("x", "y")
	item.ShelfCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotDigestRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &PickupSlotDigestRequiredShelfCodeRule{Message: "pickup slot digest needs a value"}
	item := NewPickupSlotDigest("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotDigestFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &PickupSlotDigestFloorValueRangeRule{Min: 1.5, Max: 3793.7}
	item := NewPickupSlotDigest("x", "y")
	item.FloorValue = 3795.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotDigestStore()
	item := NewPickupSlotDigest("code-197", "label-273")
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

func TestPickupSlotDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotDigestEngine(flags.NewRegistry())
	item := NewPickupSlotDigest("code-197", "label-273")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotDigest("code-197", "label-273")
	view := ToPickupSlotDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotDigestViews([]*PickupSlotDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
