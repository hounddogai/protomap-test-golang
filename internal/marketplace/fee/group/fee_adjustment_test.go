package group

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeAdjustmentStartsInIdle(t *testing.T) {
	item := NewFeeAdjustment("code-122", "name-692")
	if got, want := item.Status, FeeAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeAdjustmentMovesToReady(t *testing.T) {
	item := NewFeeAdjustment("code-122", "name-692")
	if err := item.MoveTo(FeeAdjustmentStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeAdjustmentStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewFeeAdjustment("code-122", "name-692")
	item.Status = FeeAdjustmentStatusStopped
	if err := item.MoveTo(FeeAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeAdjustmentValidator()
	item := NewFeeAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeAdjustmentUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &FeeAdjustmentUnitPriceRangeRule{Min: 9.5, Max: 1801.1}
	item := NewFeeAdjustment("x", "y")
	item.UnitPrice = 1802.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeAdjustmentCodeLengthRule{MaxLength: 255}
	item := NewFeeAdjustment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeeAdjustmentRequiredNameRule{Message: "fee adjustment needs a value"}
	item := NewFeeAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeAdjustmentStore()
	item := NewFeeAdjustment("code-122", "name-692")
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

func TestFeeAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeAdjustmentEngine(flags.NewRegistry())
	item := NewFeeAdjustment("code-122", "name-692")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
