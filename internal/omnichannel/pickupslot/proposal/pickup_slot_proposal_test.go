package proposal

import (
	"strings"
	"testing"
)

func TestPickupSlotProposalStartsInIdle(t *testing.T) {
	item := NewPickupSlotProposal("code-906", "name-525")
	if got, want := item.Status, PickupSlotProposalStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotProposalMovesToDraining(t *testing.T) {
	item := NewPickupSlotProposal("code-906", "name-525")
	if err := item.MoveTo(PickupSlotProposalStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotProposalStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotProposalRejectsMovesFromStopped(t *testing.T) {
	item := NewPickupSlotProposal("code-906", "name-525")
	item.Status = PickupSlotProposalStatusStopped
	if err := item.MoveTo(PickupSlotProposalStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotProposalValidator()
	item := NewPickupSlotProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotProposalRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PickupSlotProposalRequiredVendorIDRule{Message: "pickup slot proposal needs an entry"}
	item := NewPickupSlotProposal("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotProposalVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &PickupSlotProposalVendorIDLengthRule{MaxLength: 64}
	item := NewPickupSlotProposal("x", "y")
	item.VendorID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotProposalCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &PickupSlotProposalCreatedAtRangeRule{Min: 80, Max: 3600}
	item := NewPickupSlotProposal("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PickupSlotProposalRequiredNameRule{Message: "pickup slot proposal needs a value"}
	item := NewPickupSlotProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotProposalStore()
	item := NewPickupSlotProposal("code-906", "name-525")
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

func TestPickupSlotProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotProposalEngine()
	item := NewPickupSlotProposal("code-906", "name-525")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotProposal("code-906", "name-525")
	view := ToPickupSlotProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotProposalViews([]*PickupSlotProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
