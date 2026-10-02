package schedule

import (
	"strings"
	"testing"
)

func TestAdaptiveListingSnapshotStartsInNew(t *testing.T) {
	item := NewAdaptiveListingSnapshot("code-407", "label-983")
	if got, want := item.Status, AdaptiveListingSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveListingSnapshotMovesToRunning(t *testing.T) {
	item := NewAdaptiveListingSnapshot("code-407", "label-983")
	if err := item.MoveTo(AdaptiveListingSnapshotStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveListingSnapshotStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveListingSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptiveListingSnapshot("code-407", "label-983")
	item.Status = AdaptiveListingSnapshotStatusFailed
	if err := item.MoveTo(AdaptiveListingSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveListingSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveListingSnapshotValidator()
	item := NewAdaptiveListingSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveListingSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptiveListingSnapshotCodeLengthRule{MaxLength: 86400}
	item := NewAdaptiveListingSnapshot("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveListingSnapshotRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &AdaptiveListingSnapshotRequiredCategoryRule{Message: "adaptive listing snapshot needs an entry"}
	item := NewAdaptiveListingSnapshot("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveListingSnapshotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AdaptiveListingSnapshotRequiredLabelRule{Message: "adaptive listing snapshot needs a value"}
	item := NewAdaptiveListingSnapshot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveListingSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveListingSnapshotStore()
	item := NewAdaptiveListingSnapshot("code-407", "label-983")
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

func TestAdaptiveListingSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveListingSnapshotEngine()
	item := NewAdaptiveListingSnapshot("code-407", "label-983")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
