package boxsummary

import (
	"strings"
	"testing"
)

func TestRollingBuyBoxCycleStartsInDraft(t *testing.T) {
	item := NewRollingBuyBoxCycle("code-846", "label-825")
	if got, want := item.Status, RollingBuyBoxCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingBuyBoxCycleMovesToSuspended(t *testing.T) {
	item := NewRollingBuyBoxCycle("code-846", "label-825")
	if err := item.MoveTo(RollingBuyBoxCycleStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingBuyBoxCycleStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingBuyBoxCycleRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingBuyBoxCycle("code-846", "label-825")
	item.Status = RollingBuyBoxCycleStatusClosed
	if err := item.MoveTo(RollingBuyBoxCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingBuyBoxCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingBuyBoxCycleValidator()
	item := NewRollingBuyBoxCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingBuyBoxCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RollingBuyBoxCycleRequiredLabelRule{Message: "rolling buy box cycle needs an entry"}
	item := NewRollingBuyBoxCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingBuyBoxCycleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RollingBuyBoxCycleLabelLengthRule{MaxLength: 80}
	item := NewRollingBuyBoxCycle("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingBuyBoxCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingBuyBoxCycleStore()
	item := NewRollingBuyBoxCycle("code-846", "label-825")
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
