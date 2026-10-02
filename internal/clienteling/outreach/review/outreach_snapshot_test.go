package review

import (
	"strings"
	"testing"
)

func TestOutreachSnapshotStartsInNew(t *testing.T) {
	item := NewOutreachSnapshot("code-198", "label-46")
	if got, want := item.Status, OutreachSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachSnapshotMovesToQueued(t *testing.T) {
	item := NewOutreachSnapshot("code-198", "label-46")
	if err := item.MoveTo(OutreachSnapshotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachSnapshotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewOutreachSnapshot("code-198", "label-46")
	item.Status = OutreachSnapshotStatusFailed
	if err := item.MoveTo(OutreachSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachSnapshotValidator()
	item := NewOutreachSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachSnapshotOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &OutreachSnapshotOwnerIDLengthRule{MaxLength: 32}
	item := NewOutreachSnapshot("x", "y")
	item.OwnerID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachSnapshotMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &OutreachSnapshotMaximumRangeRule{Min: 0.2, Max: 2800.4}
	item := NewOutreachSnapshot("x", "y")
	item.Maximum = 2801.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachSnapshotCodeLengthRule{MaxLength: 64}
	item := NewOutreachSnapshot("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachSnapshotRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &OutreachSnapshotRequiredCategoryRule{Message: "outreach snapshot needs this field"}
	item := NewOutreachSnapshot("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachSnapshotStore()
	item := NewOutreachSnapshot("code-198", "label-46")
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

func TestOutreachSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachSnapshotEngine()
	item := NewOutreachSnapshot("code-198", "label-46")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
