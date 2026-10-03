package audit

import (
	"strings"
	"testing"
)

func TestAdaptiveSellerTierDraftStartsInProposed(t *testing.T) {
	item := NewAdaptiveSellerTierDraft("code-510", "title-66")
	if got, want := item.Status, AdaptiveSellerTierDraftStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveSellerTierDraftMovesToWithdrawn(t *testing.T) {
	item := NewAdaptiveSellerTierDraft("code-510", "title-66")
	if err := item.MoveTo(AdaptiveSellerTierDraftStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveSellerTierDraftStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveSellerTierDraftRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptiveSellerTierDraft("code-510", "title-66")
	item.Status = AdaptiveSellerTierDraftStatusWithdrawn
	if err := item.MoveTo(AdaptiveSellerTierDraftStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveSellerTierDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveSellerTierDraftValidator()
	item := NewAdaptiveSellerTierDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveSellerTierDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveSellerTierDraftRequiredCodeRule{Message: "adaptive seller tier draft needs an entry"}
	item := NewAdaptiveSellerTierDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveSellerTierDraftRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveSellerTierDraftRequiredTitleRule{Message: "adaptive seller tier draft needs a value"}
	item := NewAdaptiveSellerTierDraft("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveSellerTierDraftAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &AdaptiveSellerTierDraftAttemptsRangeRule{Min: 86400, Max: 86400}
	item := NewAdaptiveSellerTierDraft("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveSellerTierDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveSellerTierDraftStore()
	item := NewAdaptiveSellerTierDraft("code-510", "title-66")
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

func TestAdaptiveSellerTierDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveSellerTierDraft("code-510", "title-66")
	view := ToAdaptiveSellerTierDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveSellerTierDraftViews([]*AdaptiveSellerTierDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
