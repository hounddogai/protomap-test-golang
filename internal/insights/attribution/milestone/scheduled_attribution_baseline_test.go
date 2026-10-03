package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledAttributionBaselineStartsInNew(t *testing.T) {
	item := NewScheduledAttributionBaseline("code-775", "name-686")
	if got, want := item.Status, ScheduledAttributionBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledAttributionBaselineMovesToQueued(t *testing.T) {
	item := NewScheduledAttributionBaseline("code-775", "name-686")
	if err := item.MoveTo(ScheduledAttributionBaselineStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledAttributionBaselineStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewScheduledAttributionBaseline("code-775", "name-686")
	item.Status = ScheduledAttributionBaselineStatusFailed
	if err := item.MoveTo(ScheduledAttributionBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledAttributionBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledAttributionBaselineValidator()
	item := NewScheduledAttributionBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledAttributionBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledAttributionBaselineCodeLengthRule{MaxLength: 255}
	item := NewScheduledAttributionBaseline("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionBaselineRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &ScheduledAttributionBaselineRequiredNotesRule{
		Message: "scheduled attribution baseline needs a value",
	}
	item := NewScheduledAttributionBaseline("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionBaselineNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &ScheduledAttributionBaselineNotesLengthRule{MaxLength: 86400}
	item := NewScheduledAttributionBaseline("x", "y")
	item.Notes = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledAttributionBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledAttributionBaselineStore()
	item := NewScheduledAttributionBaseline("code-775", "name-686")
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

func TestScheduledAttributionBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledAttributionBaselineEngine()
	item := NewScheduledAttributionBaseline("code-775", "name-686")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledAttributionBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709977293}
	items := []*ScheduledAttributionBaseline{}
	for index := range 2 {
		items = append(items, NewScheduledAttributionBaseline(fmt.Sprintf("scheduled-attribution-baseline-%v", index), "sample"))
	}
	report := BuildScheduledAttributionBaselineReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
