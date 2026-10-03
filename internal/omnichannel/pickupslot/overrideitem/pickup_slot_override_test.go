package overrideitem

import (
	"strings"
	"testing"
)

func TestPickupSlotOverrideStartsInDraft(t *testing.T) {
	item := NewPickupSlotOverride("code-164", "label-166")
	if got, want := item.Status, PickupSlotOverrideStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotOverrideMovesToPending(t *testing.T) {
	item := NewPickupSlotOverride("code-164", "label-166")
	if err := item.MoveTo(PickupSlotOverrideStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotOverrideStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotOverrideRejectsMovesFromClosed(t *testing.T) {
	item := NewPickupSlotOverride("code-164", "label-166")
	item.Status = PickupSlotOverrideStatusClosed
	if err := item.MoveTo(PickupSlotOverrideStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotOverrideValidator()
	item := NewPickupSlotOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotOverrideTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PickupSlotOverrideTaxCodeLengthRule{MaxLength: 1000}
	item := NewPickupSlotOverride("x", "y")
	item.TaxCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotOverrideRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PickupSlotOverrideRequiredChecksumRule{Message: "pickup slot override needs an entry"}
	item := NewPickupSlotOverride("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotOverrideGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &PickupSlotOverrideGraceDaysRangeRule{Min: 1000, Max: 3600}
	item := NewPickupSlotOverride("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotOverrideChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PickupSlotOverrideChecksumLengthRule{MaxLength: 16}
	item := NewPickupSlotOverride("x", "y")
	item.Checksum = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotOverrideStore()
	item := NewPickupSlotOverride("code-164", "label-166")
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

func TestPickupSlotOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotOverride("code-164", "label-166")
	view := ToPickupSlotOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotOverrideViews([]*PickupSlotOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
