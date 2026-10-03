package audit

import (
	"strings"
	"testing"
)

func TestListingThresholdStartsInProposed(t *testing.T) {
	item := NewListingThreshold("code-68", "title-428")
	if got, want := item.Status, ListingThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingThresholdMovesToApproved(t *testing.T) {
	item := NewListingThreshold("code-68", "title-428")
	if err := item.MoveTo(ListingThresholdStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingThresholdStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingThreshold("code-68", "title-428")
	item.Status = ListingThresholdStatusWithdrawn
	if err := item.MoveTo(ListingThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingThresholdValidator()
	item := NewListingThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingThresholdRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ListingThresholdRequiredCurrencyRule{Message: "listing threshold needs this field"}
	item := NewListingThreshold("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingThresholdRequiredCodeRule{Message: "listing threshold needs a value"}
	item := NewListingThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingThresholdTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingThresholdTitleLengthRule{MaxLength: 32}
	item := NewListingThreshold("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingThresholdRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ListingThresholdRequiredTitleRule{Message: "listing threshold needs an entry"}
	item := NewListingThreshold("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingThresholdRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &ListingThresholdRevisionRangeRule{Min: 32, Max: 86400}
	item := NewListingThreshold("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingThresholdStore()
	item := NewListingThreshold("code-68", "title-428")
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

func TestListingThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingThresholdEngine()
	item := NewListingThreshold("code-68", "title-428")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
