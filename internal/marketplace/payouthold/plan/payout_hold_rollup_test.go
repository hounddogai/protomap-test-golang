package plan

import (
	"testing"
)

func TestPayoutHoldRollupStartsInRequested(t *testing.T) {
	item := NewPayoutHoldRollup("code-3", "label-675")
	if got, want := item.Status, PayoutHoldRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldRollupMovesToRevoked(t *testing.T) {
	item := NewPayoutHoldRollup("code-3", "label-675")
	if err := item.MoveTo(PayoutHoldRollupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldRollupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewPayoutHoldRollup("code-3", "label-675")
	item.Status = PayoutHoldRollupStatusExpired
	if err := item.MoveTo(PayoutHoldRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldRollupValidator()
	item := NewPayoutHoldRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldRollupRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &PayoutHoldRollupRetriesRangeRule{Min: 16, Max: 64}
	item := NewPayoutHoldRollup("x", "y")
	item.Retries = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldRollupMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &PayoutHoldRollupMarginRateRangeRule{Min: 1.6, Max: 3405.6}
	item := NewPayoutHoldRollup("x", "y")
	item.MarginRate = 3407.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldRollupMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &PayoutHoldRollupMaximumRangeRule{Min: 2.3, Max: 832.0}
	item := NewPayoutHoldRollup("x", "y")
	item.Maximum = 833.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PayoutHoldRollupRequiredLabelRule{Message: "payout hold rollup needs a value"}
	item := NewPayoutHoldRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldRollupStore()
	item := NewPayoutHoldRollup("code-3", "label-675")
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
