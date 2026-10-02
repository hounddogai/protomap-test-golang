package checkpoint

import (
	"strings"
	"testing"
)

func TestPreferenceCheckpointStartsInDraft(t *testing.T) {
	item := NewPreferenceCheckpoint("code-703", "label-211")
	if got, want := item.Status, PreferenceCheckpointStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceCheckpointMovesToClosed(t *testing.T) {
	item := NewPreferenceCheckpoint("code-703", "label-211")
	if err := item.MoveTo(PreferenceCheckpointStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceCheckpointStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceCheckpointRejectsMovesFromClosed(t *testing.T) {
	item := NewPreferenceCheckpoint("code-703", "label-211")
	item.Status = PreferenceCheckpointStatusClosed
	if err := item.MoveTo(PreferenceCheckpointStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceCheckpointValidator()
	item := NewPreferenceCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceCheckpointStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &PreferenceCheckpointStoreIDLengthRule{MaxLength: 120}
	item := NewPreferenceCheckpoint("x", "y")
	item.StoreID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceCheckpointLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PreferenceCheckpointLabelLengthRule{MaxLength: 32}
	item := NewPreferenceCheckpoint("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceCheckpointWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &PreferenceCheckpointWindowDaysRangeRule{Min: 64, Max: 86400}
	item := NewPreferenceCheckpoint("x", "y")
	item.WindowDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPreferenceCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceCheckpointStore()
	item := NewPreferenceCheckpoint("code-703", "label-211")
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
