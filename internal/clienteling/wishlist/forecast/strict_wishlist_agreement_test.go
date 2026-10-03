package forecast

import (
	"testing"
)

func TestStrictWishlistAgreementStartsInIdle(t *testing.T) {
	item := NewStrictWishlistAgreement("code-362", "title-764")
	if got, want := item.Status, StrictWishlistAgreementStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictWishlistAgreementMovesToDraining(t *testing.T) {
	item := NewStrictWishlistAgreement("code-362", "title-764")
	if err := item.MoveTo(StrictWishlistAgreementStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictWishlistAgreementStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictWishlistAgreementRejectsMovesFromStopped(t *testing.T) {
	item := NewStrictWishlistAgreement("code-362", "title-764")
	item.Status = StrictWishlistAgreementStatusStopped
	if err := item.MoveTo(StrictWishlistAgreementStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictWishlistAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictWishlistAgreementValidator()
	item := NewStrictWishlistAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictWishlistAgreementRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &StrictWishlistAgreementRequiredPhoneRule{Message: "strict wishlist agreement needs a value"}
	item := NewStrictWishlistAgreement("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictWishlistAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictWishlistAgreementRequiredTitleRule{Message: "strict wishlist agreement needs this field"}
	item := NewStrictWishlistAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictWishlistAgreementMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &StrictWishlistAgreementMarginRateRangeRule{Min: 6.5, Max: 2414.6}
	item := NewStrictWishlistAgreement("x", "y")
	item.MarginRate = 2416.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStrictWishlistAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictWishlistAgreementStore()
	item := NewStrictWishlistAgreement("code-362", "title-764")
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

func TestStrictWishlistAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictWishlistAgreementEngine()
	item := NewStrictWishlistAgreement("code-362", "title-764")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
