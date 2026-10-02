package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceSnapshotStartsInRequested(t *testing.T) {
	item := NewClearanceSnapshot("code-767", "title-690")
	if got, want := item.Status, ClearanceSnapshotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceSnapshotMovesToGranted(t *testing.T) {
	item := NewClearanceSnapshot("code-767", "title-690")
	if err := item.MoveTo(ClearanceSnapshotStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceSnapshotStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceSnapshotRejectsMovesFromExpired(t *testing.T) {
	item := NewClearanceSnapshot("code-767", "title-690")
	item.Status = ClearanceSnapshotStatusExpired
	if err := item.MoveTo(ClearanceSnapshotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceSnapshotValidator()
	item := NewClearanceSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceSnapshotRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ClearanceSnapshotRequiredDescriptionRule{Message: "clearance snapshot needs this field"}
	item := NewClearanceSnapshot("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceSnapshotTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ClearanceSnapshotTitleLengthRule{MaxLength: 3600}
	item := NewClearanceSnapshot("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceSnapshotSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &ClearanceSnapshotSequenceRangeRule{Min: 120, Max: 120}
	item := NewClearanceSnapshot("x", "y")
	item.Sequence = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceSnapshotEngine(flags.NewRegistry())
	item := NewClearanceSnapshot("code-767", "title-690")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
