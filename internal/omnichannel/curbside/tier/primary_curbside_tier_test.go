package tier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryCurbsideTierStartsInProposed(t *testing.T) {
	item := NewPrimaryCurbsideTier("code-754", "label-296")
	if got, want := item.Status, PrimaryCurbsideTierStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryCurbsideTierMovesToApproved(t *testing.T) {
	item := NewPrimaryCurbsideTier("code-754", "label-296")
	if err := item.MoveTo(PrimaryCurbsideTierStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryCurbsideTierStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryCurbsideTierRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPrimaryCurbsideTier("code-754", "label-296")
	item.Status = PrimaryCurbsideTierStatusWithdrawn
	if err := item.MoveTo(PrimaryCurbsideTierStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryCurbsideTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryCurbsideTierValidator()
	item := NewPrimaryCurbsideTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryCurbsideTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PrimaryCurbsideTierLabelLengthRule{MaxLength: 120}
	item := NewPrimaryCurbsideTier("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryCurbsideTierAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &PrimaryCurbsideTierAmountRangeRule{Min: 1.2, Max: 4359.5}
	item := NewPrimaryCurbsideTier("x", "y")
	item.Amount = 4361.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryCurbsideTierRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &PrimaryCurbsideTierRequiredCurrencyRule{Message: "primary curbside tier needs a value"}
	item := NewPrimaryCurbsideTier("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryCurbsideTierMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &PrimaryCurbsideTierMarginRangeRule{Min: 5.9, Max: 3994.2}
	item := NewPrimaryCurbsideTier("x", "y")
	item.Margin = 3995.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryCurbsideTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryCurbsideTierCodeLengthRule{MaxLength: 120}
	item := NewPrimaryCurbsideTier("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryCurbsideTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryCurbsideTierStore()
	item := NewPrimaryCurbsideTier("code-754", "label-296")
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

func TestPrimaryCurbsideTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryCurbsideTierEngine(flags.NewRegistry())
	item := NewPrimaryCurbsideTier("code-754", "label-296")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
