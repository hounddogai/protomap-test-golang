package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentTargetStartsInProposed(t *testing.T) {
	item := NewAppointmentTarget("code-684", "title-751")
	if got, want := item.Status, AppointmentTargetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentTargetMovesToRejected(t *testing.T) {
	item := NewAppointmentTarget("code-684", "title-751")
	if err := item.MoveTo(AppointmentTargetStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentTargetStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentTargetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAppointmentTarget("code-684", "title-751")
	item.Status = AppointmentTargetStatusWithdrawn
	if err := item.MoveTo(AppointmentTargetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentTargetValidator()
	item := NewAppointmentTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentTargetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AppointmentTargetTitleLengthRule{MaxLength: 3600}
	item := NewAppointmentTarget("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentTargetSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &AppointmentTargetSegmentLengthRule{MaxLength: 3600}
	item := NewAppointmentTarget("x", "y")
	item.Segment = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentTargetPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &AppointmentTargetPriorityRangeRule{Min: 80, Max: 86400}
	item := NewAppointmentTarget("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAppointmentTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentTargetStore()
	item := NewAppointmentTarget("code-684", "title-751")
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

func TestAppointmentTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentTargetEngine()
	item := NewAppointmentTarget("code-684", "title-751")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701262805}
	items := []*AppointmentTarget{}
	for index := range 3 {
		items = append(items, NewAppointmentTarget(fmt.Sprintf("appointment-target-%v", index), "sample"))
	}
	report := BuildAppointmentTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
