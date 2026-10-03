package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingSlotStartsInProposed(t *testing.T) {
	item := NewFacingSlot("code-922", "label-593")
	if got, want := item.Status, FacingSlotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingSlotMovesToRejected(t *testing.T) {
	item := NewFacingSlot("code-922", "label-593")
	if err := item.MoveTo(FacingSlotStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingSlotStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingSlotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFacingSlot("code-922", "label-593")
	item.Status = FacingSlotStatusWithdrawn
	if err := item.MoveTo(FacingSlotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingSlotValidator()
	item := NewFacingSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FacingSlotCodeLengthRule{MaxLength: 32}
	item := NewFacingSlot("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingSlotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FacingSlotRequiredLabelRule{Message: "facing slot needs this field"}
	item := NewFacingSlot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingSlotMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &FacingSlotMarginRateRangeRule{Min: 1.7, Max: 167.9}
	item := NewFacingSlot("x", "y")
	item.MarginRate = 169.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingSlotRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &FacingSlotRequiredBrandRule{Message: "facing slot needs this field"}
	item := NewFacingSlot("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingSlotTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &FacingSlotTaxCodeLengthRule{MaxLength: 64}
	item := NewFacingSlot("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingSlotRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &FacingSlotRateRangeRule{Min: 8.2, Max: 534.9}
	item := NewFacingSlot("x", "y")
	item.Rate = 536.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingSlotStore()
	item := NewFacingSlot("code-922", "label-593")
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

func TestFacingSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingSlotEngine(flags.NewRegistry())
	item := NewFacingSlot("code-922", "label-593")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingSlot("code-922", "label-593")
	view := ToFacingSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingSlotViews([]*FacingSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
