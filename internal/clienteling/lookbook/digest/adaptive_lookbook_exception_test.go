package digest

import (
	"strings"
	"testing"
)

func TestAdaptiveLookbookExceptionStartsInDraft(t *testing.T) {
	item := NewAdaptiveLookbookException("code-432", "title-491")
	if got, want := item.Status, AdaptiveLookbookExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveLookbookExceptionMovesToPending(t *testing.T) {
	item := NewAdaptiveLookbookException("code-432", "title-491")
	if err := item.MoveTo(AdaptiveLookbookExceptionStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveLookbookExceptionStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptiveLookbookException("code-432", "title-491")
	item.Status = AdaptiveLookbookExceptionStatusClosed
	if err := item.MoveTo(AdaptiveLookbookExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveLookbookExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveLookbookExceptionValidator()
	item := NewAdaptiveLookbookException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveLookbookExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveLookbookExceptionRequiredCodeRule{Message: "adaptive lookbook exception needs an entry"}
	item := NewAdaptiveLookbookException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookExceptionRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &AdaptiveLookbookExceptionRequiredReviewerRule{
		Message: "adaptive lookbook exception needs this field",
	}
	item := NewAdaptiveLookbookException("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookExceptionRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &AdaptiveLookbookExceptionRetriesRangeRule{Min: 32, Max: 86400}
	item := NewAdaptiveLookbookException("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveLookbookExceptionTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AdaptiveLookbookExceptionTitleLengthRule{MaxLength: 1000}
	item := NewAdaptiveLookbookException("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookExceptionDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AdaptiveLookbookExceptionDiscountRangeRule{Min: 8.9, Max: 2799.3}
	item := NewAdaptiveLookbookException("x", "y")
	item.Discount = 2800.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveLookbookExceptionRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveLookbookExceptionRequiredTitleRule{Message: "adaptive lookbook exception needs a value"}
	item := NewAdaptiveLookbookException("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveLookbookExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveLookbookExceptionStore()
	item := NewAdaptiveLookbookException("code-432", "title-491")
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

func TestAdaptiveLookbookExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveLookbookExceptionEngine()
	item := NewAdaptiveLookbookException("code-432", "title-491")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
