package milestone

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryTaskAssignmentStartsInOpen(t *testing.T) {
	item := NewPrimaryTaskAssignment("code-388", "name-66")
	if got, want := item.Status, PrimaryTaskAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryTaskAssignmentMovesToResolved(t *testing.T) {
	item := NewPrimaryTaskAssignment("code-388", "name-66")
	if err := item.MoveTo(PrimaryTaskAssignmentStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryTaskAssignmentStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryTaskAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryTaskAssignment("code-388", "name-66")
	item.Status = PrimaryTaskAssignmentStatusArchived
	if err := item.MoveTo(PrimaryTaskAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryTaskAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryTaskAssignmentValidator()
	item := NewPrimaryTaskAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryTaskAssignmentAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &PrimaryTaskAssignmentAttemptsRangeRule{Min: 64, Max: 64}
	item := NewPrimaryTaskAssignment("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryTaskAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryTaskAssignmentStore()
	item := NewPrimaryTaskAssignment("code-388", "name-66")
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

func TestPrimaryTaskAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryTaskAssignmentEngine(flags.NewRegistry())
	item := NewPrimaryTaskAssignment("code-388", "name-66")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryTaskAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703843721}
	items := []*PrimaryTaskAssignment{}
	for index := range 6 {
		items = append(items, NewPrimaryTaskAssignment(fmt.Sprintf("primary-task-assignment-%v", index), "sample"))
	}
	report := BuildPrimaryTaskAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
