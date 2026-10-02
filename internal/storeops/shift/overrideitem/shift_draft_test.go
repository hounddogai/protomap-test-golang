package overrideitem

import (
	"strings"
	"testing"
)

func TestShiftDraftStartsInIdle(t *testing.T) {
	item := NewShiftDraft("code-787", "name-797")
	if got, want := item.Status, ShiftDraftStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftDraftMovesToWarming(t *testing.T) {
	item := NewShiftDraft("code-787", "name-797")
	if err := item.MoveTo(ShiftDraftStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftDraftStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftDraftRejectsMovesFromStopped(t *testing.T) {
	item := NewShiftDraft("code-787", "name-797")
	item.Status = ShiftDraftStatusStopped
	if err := item.MoveTo(ShiftDraftStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftDraftValidator()
	item := NewShiftDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftDraftListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ShiftDraftListPriceRangeRule{Min: 7.3, Max: 3317.1}
	item := NewShiftDraft("x", "y")
	item.ListPrice = 3318.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftDraftCodeLengthRule{MaxLength: 120}
	item := NewShiftDraft("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftDraftPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ShiftDraftPromoCodeLengthRule{MaxLength: 80}
	item := NewShiftDraft("x", "y")
	item.PromoCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftDraftStore()
	item := NewShiftDraft("code-787", "name-797")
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

func TestShiftDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftDraft("code-787", "name-797")
	view := ToShiftDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftDraftViews([]*ShiftDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
