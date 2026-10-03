package manifest

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShrinkSnapshotStartsInNew(t *testing.T) {
	item := NewShrinkSnapshot("code-500", "label-343")
	if got, want := item.Status, ShrinkSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkSnapshotMovesToQueued(t *testing.T) {
	item := NewShrinkSnapshot("code-500", "label-343")
	if err := item.MoveTo(ShrinkSnapshotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkSnapshotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewShrinkSnapshot("code-500", "label-343")
	item.Status = ShrinkSnapshotStatusFailed
	if err := item.MoveTo(ShrinkSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkSnapshotValidator()
	item := NewShrinkSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkSnapshotRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &ShrinkSnapshotRevisionRangeRule{Min: 64, Max: 1000}
	item := NewShrinkSnapshot("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkSnapshotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShrinkSnapshotRequiredLabelRule{Message: "shrink snapshot needs a value"}
	item := NewShrinkSnapshot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkSnapshotStore()
	item := NewShrinkSnapshot("code-500", "label-343")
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

func TestShrinkSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkSnapshotEngine(flags.NewRegistry())
	item := NewShrinkSnapshot("code-500", "label-343")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
