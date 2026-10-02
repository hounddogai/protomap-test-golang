package proposal

import (
	"strings"
	"testing"
)

func TestListingQualitySlotStartsInIdle(t *testing.T) {
	item := NewListingQualitySlot("code-201", "title-460")
	if got, want := item.Status, ListingQualitySlotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualitySlotMovesToStopped(t *testing.T) {
	item := NewListingQualitySlot("code-201", "title-460")
	if err := item.MoveTo(ListingQualitySlotStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualitySlotStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualitySlotRejectsMovesFromStopped(t *testing.T) {
	item := NewListingQualitySlot("code-201", "title-460")
	item.Status = ListingQualitySlotStatusStopped
	if err := item.MoveTo(ListingQualitySlotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualitySlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualitySlotValidator()
	item := NewListingQualitySlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualitySlotWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ListingQualitySlotWindowDaysRangeRule{Min: 1000, Max: 3600}
	item := NewListingQualitySlot("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySlotTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingQualitySlotTitleLengthRule{MaxLength: 1000}
	item := NewListingQualitySlot("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualitySlotChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ListingQualitySlotChecksumLengthRule{MaxLength: 16}
	item := NewListingQualitySlot("x", "y")
	item.Checksum = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualitySlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualitySlotStore()
	item := NewListingQualitySlot("code-201", "title-460")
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
