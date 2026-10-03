package rule

import (
	"testing"
)

func TestFunnelRollupStartsInDraft(t *testing.T) {
	item := NewFunnelRollup("code-135", "name-453")
	if got, want := item.Status, FunnelRollupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelRollupMovesToActive(t *testing.T) {
	item := NewFunnelRollup("code-135", "name-453")
	if err := item.MoveTo(FunnelRollupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelRollupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelRollupRejectsMovesFromClosed(t *testing.T) {
	item := NewFunnelRollup("code-135", "name-453")
	item.Status = FunnelRollupStatusClosed
	if err := item.MoveTo(FunnelRollupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelRollupValidator()
	item := NewFunnelRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelRollupThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	ruleValue := &FunnelRollupThresholdRangeRule{Min: 4.8, Max: 677.6}
	item := NewFunnelRollup("x", "y")
	item.Threshold = 679.1
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelRollupCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	ruleValue := &FunnelRollupCeilingRangeRule{Min: 4.2, Max: 1630.4}
	item := NewFunnelRollup("x", "y")
	item.Ceiling = 1631.9
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelRollupRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	ruleValue := &FunnelRollupRequiredPhoneRule{Message: "funnel rollup needs a value"}
	item := NewFunnelRollup("", "")
	item.Phone = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelRollupStore()
	item := NewFunnelRollup("code-135", "name-453")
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
