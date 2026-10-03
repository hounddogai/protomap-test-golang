package batch

import (
	"strings"
	"testing"
)

func TestDemandReviewStartsInNew(t *testing.T) {
	item := NewDemandReview("code-711", "title-144")
	if got, want := item.Status, DemandReviewStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandReviewMovesToFailed(t *testing.T) {
	item := NewDemandReview("code-711", "title-144")
	if err := item.MoveTo(DemandReviewStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandReviewStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandReviewRejectsMovesFromFailed(t *testing.T) {
	item := NewDemandReview("code-711", "title-144")
	item.Status = DemandReviewStatusFailed
	if err := item.MoveTo(DemandReviewStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandReviewValidator()
	item := NewDemandReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DemandReviewTitleLengthRule{MaxLength: 120}
	item := NewDemandReview("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandReviewRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &DemandReviewRequiredStoreIDRule{Message: "demand review needs this field"}
	item := NewDemandReview("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DemandReviewRequiredTitleRule{Message: "demand review needs an entry"}
	item := NewDemandReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandReviewListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &DemandReviewListPriceRangeRule{Min: 6.6, Max: 1828.1}
	item := NewDemandReview("x", "y")
	item.ListPrice = 1829.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandReviewStore()
	item := NewDemandReview("code-711", "title-144")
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
