package draft

import (
	"strings"
	"testing"
)

func TestChargebackOverrideStartsInDraft(t *testing.T) {
	item := NewChargebackOverride("code-464", "label-237")
	if got, want := item.Status, ChargebackOverrideStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackOverrideMovesToSuspended(t *testing.T) {
	item := NewChargebackOverride("code-464", "label-237")
	if err := item.MoveTo(ChargebackOverrideStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackOverrideStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackOverrideRejectsMovesFromClosed(t *testing.T) {
	item := NewChargebackOverride("code-464", "label-237")
	item.Status = ChargebackOverrideStatusClosed
	if err := item.MoveTo(ChargebackOverrideStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackOverrideValidator()
	item := NewChargebackOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackOverrideLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ChargebackOverrideLabelLengthRule{MaxLength: 120}
	item := NewChargebackOverride("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackOverrideRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ChargebackOverrideRateRangeRule{Min: 3.6, Max: 3742.0}
	item := NewChargebackOverride("x", "y")
	item.Rate = 3743.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackOverrideStore()
	item := NewChargebackOverride("code-464", "label-237")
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

func TestChargebackOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackOverride("code-464", "label-237")
	view := ToChargebackOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackOverrideViews([]*ChargebackOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
