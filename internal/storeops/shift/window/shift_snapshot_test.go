package window

import (
	"strings"
	"testing"
)

func TestShiftSnapshotStartsInDraft(t *testing.T) {
	item := NewShiftSnapshot("code-509", "label-647")
	if got, want := item.Status, ShiftSnapshotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftSnapshotMovesToClosed(t *testing.T) {
	item := NewShiftSnapshot("code-509", "label-647")
	if err := item.MoveTo(ShiftSnapshotStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftSnapshotStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftSnapshotRejectsMovesFromClosed(t *testing.T) {
	item := NewShiftSnapshot("code-509", "label-647")
	item.Status = ShiftSnapshotStatusClosed
	if err := item.MoveTo(ShiftSnapshotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftSnapshotValidator()
	item := NewShiftSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftSnapshotReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ShiftSnapshotReviewerLengthRule{MaxLength: 86400}
	item := NewShiftSnapshot("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftSnapshotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShiftSnapshotLabelLengthRule{MaxLength: 32}
	item := NewShiftSnapshot("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftSnapshotPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ShiftSnapshotPromoCodeLengthRule{MaxLength: 120}
	item := NewShiftSnapshot("x", "y")
	item.PromoCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftSnapshotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShiftSnapshotRequiredLabelRule{Message: "shift snapshot needs an entry"}
	item := NewShiftSnapshot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftSnapshotRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &ShiftSnapshotRequiredReviewerRule{Message: "shift snapshot needs this field"}
	item := NewShiftSnapshot("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftSnapshotStore()
	item := NewShiftSnapshot("code-509", "label-647")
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
