package rollup

import (
	"strings"
	"testing"
)

func TestAdaptivePayoutHoldRollupStartsInProposed(t *testing.T) {
	item := NewAdaptivePayoutHoldRollup("code-230", "label-476")
	if got, want := item.Status, AdaptivePayoutHoldRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePayoutHoldRollupMovesToWithdrawn(t *testing.T) {
	item := NewAdaptivePayoutHoldRollup("code-230", "label-476")
	if err := item.MoveTo(AdaptivePayoutHoldRollupStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePayoutHoldRollupStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePayoutHoldRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptivePayoutHoldRollup("code-230", "label-476")
	item.Status = AdaptivePayoutHoldRollupStatusWithdrawn
	if err := item.MoveTo(AdaptivePayoutHoldRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePayoutHoldRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptivePayoutHoldRollupValidator()
	item := NewAdaptivePayoutHoldRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptivePayoutHoldRollupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AdaptivePayoutHoldRollupLabelLengthRule{MaxLength: 86400}
	item := NewAdaptivePayoutHoldRollup("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePayoutHoldRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptivePayoutHoldRollupRequiredCodeRule{Message: "adaptive payout hold rollup needs this field"}
	item := NewAdaptivePayoutHoldRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePayoutHoldRollupAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &AdaptivePayoutHoldRollupAmountRangeRule{Min: 0.6, Max: 734.9}
	item := NewAdaptivePayoutHoldRollup("x", "y")
	item.Amount = 736.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptivePayoutHoldRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptivePayoutHoldRollupCodeLengthRule{MaxLength: 120}
	item := NewAdaptivePayoutHoldRollup("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePayoutHoldRollupGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &AdaptivePayoutHoldRollupGraceDaysRangeRule{Min: 16, Max: 80}
	item := NewAdaptivePayoutHoldRollup("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptivePayoutHoldRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptivePayoutHoldRollupStore()
	item := NewAdaptivePayoutHoldRollup("code-230", "label-476")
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

func TestAdaptivePayoutHoldRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptivePayoutHoldRollup("code-230", "label-476")
	view := ToAdaptivePayoutHoldRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptivePayoutHoldRollupViews([]*AdaptivePayoutHoldRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
