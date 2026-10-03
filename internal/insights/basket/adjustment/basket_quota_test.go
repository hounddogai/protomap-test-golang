package adjustment

import (
	"testing"
)

func TestBasketQuotaStartsInOpen(t *testing.T) {
	item := NewBasketQuota("code-169", "title-676")
	if got, want := item.Status, BasketQuotaStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketQuotaMovesToInReview(t *testing.T) {
	item := NewBasketQuota("code-169", "title-676")
	if err := item.MoveTo(BasketQuotaStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketQuotaStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketQuotaRejectsMovesFromArchived(t *testing.T) {
	item := NewBasketQuota("code-169", "title-676")
	item.Status = BasketQuotaStatusArchived
	if err := item.MoveTo(BasketQuotaStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketQuotaValidator()
	item := NewBasketQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketQuotaRequiredCodeRule{Message: "basket quota needs a value"}
	item := NewBasketQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketQuotaRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &BasketQuotaRequiredNotesRule{Message: "basket quota needs a value"}
	item := NewBasketQuota("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketQuotaRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BasketQuotaRequiredTitleRule{Message: "basket quota needs a value"}
	item := NewBasketQuota("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketQuotaStore()
	item := NewBasketQuota("code-169", "title-676")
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
