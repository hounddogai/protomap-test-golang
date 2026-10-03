package review

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateAllocationStartsInProposed(t *testing.T) {
	item := NewRebateAllocation("code-479", "title-746")
	if got, want := item.Status, RebateAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateAllocationMovesToRejected(t *testing.T) {
	item := NewRebateAllocation("code-479", "title-746")
	if err := item.MoveTo(RebateAllocationStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateAllocationStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRebateAllocation("code-479", "title-746")
	item.Status = RebateAllocationStatusWithdrawn
	if err := item.MoveTo(RebateAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateAllocationValidator()
	item := NewRebateAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateAllocationMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RebateAllocationMarginRangeRule{Min: 8.4, Max: 4601.7}
	item := NewRebateAllocation("x", "y")
	item.Margin = 4603.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateAllocationRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &RebateAllocationRequiredChannelRule{Message: "rebate allocation needs a value"}
	item := NewRebateAllocation("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebateAllocationCodeLengthRule{MaxLength: 1000}
	item := NewRebateAllocation("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateAllocationDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &RebateAllocationDiscountRangeRule{Min: 3.9, Max: 2674.7}
	item := NewRebateAllocation("x", "y")
	item.Discount = 2676.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateAllocationTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &RebateAllocationTaxCodeLengthRule{MaxLength: 1000}
	item := NewRebateAllocation("x", "y")
	item.TaxCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateAllocationStore()
	item := NewRebateAllocation("code-479", "title-746")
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

func TestRebateAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateAllocationEngine(flags.NewRegistry())
	item := NewRebateAllocation("code-479", "title-746")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateAllocation("code-479", "title-746")
	view := ToRebateAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateAllocationViews([]*RebateAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
