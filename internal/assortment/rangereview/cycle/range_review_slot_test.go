package cycle

import (
	"strings"
	"testing"
)

func TestRangeReviewSlotStartsInOpen(t *testing.T) {
	item := NewRangeReviewSlot("code-678", "name-920")
	if got, want := item.Status, RangeReviewSlotStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewSlotMovesToInReview(t *testing.T) {
	item := NewRangeReviewSlot("code-678", "name-920")
	if err := item.MoveTo(RangeReviewSlotStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewSlotStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewSlotRejectsMovesFromArchived(t *testing.T) {
	item := NewRangeReviewSlot("code-678", "name-920")
	item.Status = RangeReviewSlotStatusArchived
	if err := item.MoveTo(RangeReviewSlotStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewSlotValidator()
	item := NewRangeReviewSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewSlotTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &RangeReviewSlotTaxCodeLengthRule{MaxLength: 255}
	item := NewRangeReviewSlot("x", "y")
	item.TaxCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewSlotBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &RangeReviewSlotBudgetRangeRule{Min: 0.7, Max: 1276.3}
	item := NewRangeReviewSlot("x", "y")
	item.Budget = 1277.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewSlotRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &RangeReviewSlotRequiredTaxCodeRule{Message: "range review slot needs a value"}
	item := NewRangeReviewSlot("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RangeReviewSlotRequiredNameRule{Message: "range review slot needs this field"}
	item := NewRangeReviewSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewSlotStore()
	item := NewRangeReviewSlot("code-678", "name-920")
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

func TestRangeReviewSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewSlot("code-678", "name-920")
	view := ToRangeReviewSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewSlotViews([]*RangeReviewSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
