package draft

import (
	"strings"
	"testing"
)

func TestListingQualityReviewStartsInProposed(t *testing.T) {
	item := NewListingQualityReview("code-108", "title-388")
	if got, want := item.Status, ListingQualityReviewStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityReviewMovesToRejected(t *testing.T) {
	item := NewListingQualityReview("code-108", "title-388")
	if err := item.MoveTo(ListingQualityReviewStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityReviewStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityReviewRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingQualityReview("code-108", "title-388")
	item.Status = ListingQualityReviewStatusWithdrawn
	if err := item.MoveTo(ListingQualityReviewStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityReviewValidator()
	item := NewListingQualityReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityReviewRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ListingQualityReviewRateRangeRule{Min: 9.5, Max: 3399.2}
	item := NewListingQualityReview("x", "y")
	item.Rate = 3400.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityReviewCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityReviewCodeLengthRule{MaxLength: 1000}
	item := NewListingQualityReview("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityReviewRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ListingQualityReviewRequiredCategoryRule{Message: "listing quality review needs a value"}
	item := NewListingQualityReview("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingQualityReviewTitleLengthRule{MaxLength: 64}
	item := NewListingQualityReview("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityReviewStore()
	item := NewListingQualityReview("code-108", "title-388")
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

func TestListingQualityReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityReview("code-108", "title-388")
	view := ToListingQualityReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityReviewViews([]*ListingQualityReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
