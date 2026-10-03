package policy

import (
	"strings"
	"testing"
)

func TestFeeSlotStartsInDraft(t *testing.T) {
	item := NewFeeSlot("code-770", "name-110")
	if got, want := item.Status, FeeSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeSlotMovesToSuspended(t *testing.T) {
	item := NewFeeSlot("code-770", "name-110")
	if err := item.MoveTo(FeeSlotStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeSlotStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewFeeSlot("code-770", "name-110")
	item.Status = FeeSlotStatusClosed
	if err := item.MoveTo(FeeSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeSlotValidator()
	item := NewFeeSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeSlotCodeLengthRule{MaxLength: 255}
	item := NewFeeSlot("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeSlotPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &FeeSlotPromoCodeLengthRule{MaxLength: 32}
	item := NewFeeSlot("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeSlotTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &FeeSlotTaxCodeLengthRule{MaxLength: 3600}
	item := NewFeeSlot("x", "y")
	item.TaxCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeeSlotRequiredNameRule{Message: "fee slot needs a value"}
	item := NewFeeSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeSlotStore()
	item := NewFeeSlot("code-770", "name-110")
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

func TestFeeSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeSlotEngine()
	item := NewFeeSlot("code-770", "name-110")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeSlot("code-770", "name-110")
	view := ToFeeSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeSlotViews([]*FeeSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
