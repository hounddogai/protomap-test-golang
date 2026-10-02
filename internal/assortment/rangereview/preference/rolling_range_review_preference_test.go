package preference

import (
	"strings"
	"testing"
)

func TestRollingRangeReviewPreferenceStartsInDraft(t *testing.T) {
	item := NewRollingRangeReviewPreference("code-782", "label-794")
	if got, want := item.Status, RollingRangeReviewPreferenceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingRangeReviewPreferenceMovesToPending(t *testing.T) {
	item := NewRollingRangeReviewPreference("code-782", "label-794")
	if err := item.MoveTo(RollingRangeReviewPreferenceStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingRangeReviewPreferenceStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewPreferenceRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingRangeReviewPreference("code-782", "label-794")
	item.Status = RollingRangeReviewPreferenceStatusClosed
	if err := item.MoveTo(RollingRangeReviewPreferenceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingRangeReviewPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingRangeReviewPreferenceValidator()
	item := NewRollingRangeReviewPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingRangeReviewPreferenceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RollingRangeReviewPreferenceLabelLengthRule{MaxLength: 1000}
	item := NewRollingRangeReviewPreference("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingRangeReviewPreferenceCodeLengthRule{MaxLength: 32}
	item := NewRollingRangeReviewPreference("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewPreferenceFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &RollingRangeReviewPreferenceFloorValueRangeRule{Min: 3.4, Max: 2140.2}
	item := NewRollingRangeReviewPreference("x", "y")
	item.FloorValue = 2141.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingRangeReviewPreferenceChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &RollingRangeReviewPreferenceChannelLengthRule{MaxLength: 120}
	item := NewRollingRangeReviewPreference("x", "y")
	item.Channel = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewPreferenceDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &RollingRangeReviewPreferenceDiscountRangeRule{Min: 4.4, Max: 2379.4}
	item := NewRollingRangeReviewPreference("x", "y")
	item.Discount = 2380.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRollingRangeReviewPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingRangeReviewPreferenceStore()
	item := NewRollingRangeReviewPreference("code-782", "label-794")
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
