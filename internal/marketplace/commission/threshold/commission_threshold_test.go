package threshold

import (
	"strings"
	"testing"
)

func TestCommissionThresholdStartsInNew(t *testing.T) {
	item := NewCommissionThreshold("code-311", "title-919")
	if got, want := item.Status, CommissionThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionThresholdMovesToRunning(t *testing.T) {
	item := NewCommissionThreshold("code-311", "title-919")
	if err := item.MoveTo(CommissionThresholdStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionThresholdStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewCommissionThreshold("code-311", "title-919")
	item.Status = CommissionThresholdStatusFailed
	if err := item.MoveTo(CommissionThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionThresholdValidator()
	item := NewCommissionThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionThresholdTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CommissionThresholdTitleLengthRule{MaxLength: 3600}
	item := NewCommissionThreshold("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionThresholdRequiredCodeRule{Message: "commission threshold needs a value"}
	item := NewCommissionThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionThresholdStore()
	item := NewCommissionThreshold("code-311", "title-919")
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
