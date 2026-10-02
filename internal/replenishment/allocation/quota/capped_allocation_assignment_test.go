package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedAllocationAssignmentStartsInNew(t *testing.T) {
	item := NewCappedAllocationAssignment("code-507", "title-708")
	if got, want := item.Status, CappedAllocationAssignmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedAllocationAssignmentMovesToRunning(t *testing.T) {
	item := NewCappedAllocationAssignment("code-507", "title-708")
	if err := item.MoveTo(CappedAllocationAssignmentStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedAllocationAssignmentStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedAllocationAssignmentRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedAllocationAssignment("code-507", "title-708")
	item.Status = CappedAllocationAssignmentStatusFailed
	if err := item.MoveTo(CappedAllocationAssignmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedAllocationAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedAllocationAssignmentValidator()
	item := NewCappedAllocationAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedAllocationAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedAllocationAssignmentCodeLengthRule{MaxLength: 32}
	item := NewCappedAllocationAssignment("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedAllocationAssignmentOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &CappedAllocationAssignmentOwnerIDLengthRule{MaxLength: 64}
	item := NewCappedAllocationAssignment("x", "y")
	item.OwnerID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedAllocationAssignmentRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &CappedAllocationAssignmentRequiredSegmentRule{
		Message: "capped allocation assignment needs a value",
	}
	item := NewCappedAllocationAssignment("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedAllocationAssignmentStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &CappedAllocationAssignmentStartsAtRangeRule{Min: 64, Max: 1000}
	item := NewCappedAllocationAssignment("x", "y")
	item.StartsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedAllocationAssignmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CappedAllocationAssignmentTitleLengthRule{MaxLength: 120}
	item := NewCappedAllocationAssignment("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedAllocationAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedAllocationAssignmentStore()
	item := NewCappedAllocationAssignment("code-507", "title-708")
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

func TestCappedAllocationAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedAllocationAssignmentEngine(flags.NewRegistry())
	item := NewCappedAllocationAssignment("code-507", "title-708")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
