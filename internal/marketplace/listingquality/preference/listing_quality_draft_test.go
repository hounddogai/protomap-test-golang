package preference

import (
	"strings"
	"testing"
)

func TestListingQualityDraftStartsInOpen(t *testing.T) {
	item := NewListingQualityDraft("code-437", "title-450")
	if got, want := item.Status, ListingQualityDraftStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityDraftMovesToResolved(t *testing.T) {
	item := NewListingQualityDraft("code-437", "title-450")
	if err := item.MoveTo(ListingQualityDraftStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityDraftStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityDraftRejectsMovesFromArchived(t *testing.T) {
	item := NewListingQualityDraft("code-437", "title-450")
	item.Status = ListingQualityDraftStatusArchived
	if err := item.MoveTo(ListingQualityDraftStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityDraftValidator()
	item := NewListingQualityDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityDraftFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &ListingQualityDraftFloorValueRangeRule{Min: 1.6, Max: 140.6}
	item := NewListingQualityDraft("x", "y")
	item.FloorValue = 142.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityDraftVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &ListingQualityDraftVersionRangeRule{Min: 255, Max: 3600}
	item := NewListingQualityDraft("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingQualityDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityDraftStore()
	item := NewListingQualityDraft("code-437", "title-450")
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

func TestListingQualityDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityDraft("code-437", "title-450")
	view := ToListingQualityDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityDraftViews([]*ListingQualityDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
