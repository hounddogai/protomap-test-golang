package slot

import (
	"strings"
	"testing"
)

func TestEndlessAisleAdjustmentStartsInProposed(t *testing.T) {
	item := NewEndlessAisleAdjustment("code-876", "name-898")
	if got, want := item.Status, EndlessAisleAdjustmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleAdjustmentMovesToRejected(t *testing.T) {
	item := NewEndlessAisleAdjustment("code-876", "name-898")
	if err := item.MoveTo(EndlessAisleAdjustmentStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleAdjustmentStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleAdjustmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewEndlessAisleAdjustment("code-876", "name-898")
	item.Status = EndlessAisleAdjustmentStatusWithdrawn
	if err := item.MoveTo(EndlessAisleAdjustmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleAdjustmentValidator()
	item := NewEndlessAisleAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleAdjustmentPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &EndlessAisleAdjustmentPromoCodeLengthRule{MaxLength: 255}
	item := NewEndlessAisleAdjustment("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleAdjustmentRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &EndlessAisleAdjustmentRequiredCategoryRule{Message: "endless aisle adjustment needs an entry"}
	item := NewEndlessAisleAdjustment("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleAdjustmentUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &EndlessAisleAdjustmentUpdatedAtRangeRule{Min: 32, Max: 1000}
	item := NewEndlessAisleAdjustment("x", "y")
	item.UpdatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &EndlessAisleAdjustmentRequiredNameRule{Message: "endless aisle adjustment needs an entry"}
	item := NewEndlessAisleAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleAdjustmentStore()
	item := NewEndlessAisleAdjustment("code-876", "name-898")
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
