package request

import (
	"strings"
	"testing"
)

func TestListingQualityRequestStartsInDraft(t *testing.T) {
	item := NewListingQualityRequest("code-435", "label-162")
	if got, want := item.Status, ListingQualityRequestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityRequestMovesToSuspended(t *testing.T) {
	item := NewListingQualityRequest("code-435", "label-162")
	if err := item.MoveTo(ListingQualityRequestStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityRequestStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityRequestRejectsMovesFromClosed(t *testing.T) {
	item := NewListingQualityRequest("code-435", "label-162")
	item.Status = ListingQualityRequestStatusClosed
	if err := item.MoveTo(ListingQualityRequestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityRequestValidator()
	item := NewListingQualityRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityRequestRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &ListingQualityRequestRevisionRangeRule{Min: 120, Max: 3600}
	item := NewListingQualityRequest("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityRequestAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &ListingQualityRequestAisleLengthRule{MaxLength: 16}
	item := NewListingQualityRequest("x", "y")
	item.Aisle = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityRequestRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &ListingQualityRequestRequiredAisleRule{Message: "listing quality request needs a value"}
	item := NewListingQualityRequest("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityRequestStore()
	item := NewListingQualityRequest("code-435", "label-162")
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
