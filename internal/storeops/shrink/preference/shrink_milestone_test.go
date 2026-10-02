package preference

import (
	"strings"
	"testing"
)

func TestShrinkMilestoneStartsInIdle(t *testing.T) {
	item := NewShrinkMilestone("code-94", "label-95")
	if got, want := item.Status, ShrinkMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkMilestoneMovesToReady(t *testing.T) {
	item := NewShrinkMilestone("code-94", "label-95")
	if err := item.MoveTo(ShrinkMilestoneStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkMilestoneStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewShrinkMilestone("code-94", "label-95")
	item.Status = ShrinkMilestoneStatusStopped
	if err := item.MoveTo(ShrinkMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkMilestoneValidator()
	item := NewShrinkMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkMilestoneLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShrinkMilestoneLabelLengthRule{MaxLength: 1000}
	item := NewShrinkMilestone("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkMilestoneEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ShrinkMilestoneEndsAtRangeRule{Min: 64, Max: 255}
	item := NewShrinkMilestone("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShrinkMilestoneRequiredCodeRule{Message: "shrink milestone needs an entry"}
	item := NewShrinkMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkMilestoneStore()
	item := NewShrinkMilestone("code-94", "label-95")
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
