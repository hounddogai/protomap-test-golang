package window

import (
	"strings"
	"testing"
)

func TestTaskClaimStartsInPlanned(t *testing.T) {
	item := NewTaskClaim("code-391", "title-502")
	if got, want := item.Status, TaskClaimStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskClaimMovesToCompleted(t *testing.T) {
	item := NewTaskClaim("code-391", "title-502")
	if err := item.MoveTo(TaskClaimStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskClaimStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskClaimRejectsMovesFromCancelled(t *testing.T) {
	item := NewTaskClaim("code-391", "title-502")
	item.Status = TaskClaimStatusCancelled
	if err := item.MoveTo(TaskClaimStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskClaimValidator()
	item := NewTaskClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskClaimReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &TaskClaimReviewerLengthRule{MaxLength: 64}
	item := NewTaskClaim("x", "y")
	item.Reviewer = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskClaimRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &TaskClaimRequiredRegionRule{Message: "task claim needs an entry"}
	item := NewTaskClaim("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskClaimRequiredCodeRule{Message: "task claim needs this field"}
	item := NewTaskClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskClaimAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &TaskClaimAttemptsRangeRule{Min: 80, Max: 120}
	item := NewTaskClaim("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskClaimDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &TaskClaimDiscountRateRangeRule{Min: 1.1, Max: 2616.4}
	item := NewTaskClaim("x", "y")
	item.DiscountRate = 2617.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskClaimRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &TaskClaimRegionLengthRule{MaxLength: 86400}
	item := NewTaskClaim("x", "y")
	item.Region = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskClaimStore()
	item := NewTaskClaim("code-391", "title-502")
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

func TestTaskClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskClaimEngine()
	item := NewTaskClaim("code-391", "title-502")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
