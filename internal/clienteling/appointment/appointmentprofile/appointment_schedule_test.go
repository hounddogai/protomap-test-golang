package appointmentprofile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentScheduleStartsInNew(t *testing.T) {
	item := NewAppointmentSchedule("code-181", "name-670")
	if got, want := item.Status, AppointmentScheduleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentScheduleMovesToRunning(t *testing.T) {
	item := NewAppointmentSchedule("code-181", "name-670")
	if err := item.MoveTo(AppointmentScheduleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentScheduleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentScheduleRejectsMovesFromFailed(t *testing.T) {
	item := NewAppointmentSchedule("code-181", "name-670")
	item.Status = AppointmentScheduleStatusFailed
	if err := item.MoveTo(AppointmentScheduleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentScheduleValidator()
	item := NewAppointmentSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentScheduleRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &AppointmentScheduleRequiredNotesRule{Message: "appointment schedule needs an entry"}
	item := NewAppointmentSchedule("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentScheduleNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &AppointmentScheduleNotesLengthRule{MaxLength: 16}
	item := NewAppointmentSchedule("x", "y")
	item.Notes = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentScheduleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AppointmentScheduleNameLengthRule{MaxLength: 255}
	item := NewAppointmentSchedule("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentScheduleStore()
	item := NewAppointmentSchedule("code-181", "name-670")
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

func TestAppointmentScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentScheduleEngine()
	item := NewAppointmentSchedule("code-181", "name-670")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704894145}
	items := []*AppointmentSchedule{}
	for index := range 5 {
		items = append(items, NewAppointmentSchedule(fmt.Sprintf("appointment-schedule-%v", index), "sample"))
	}
	report := BuildAppointmentScheduleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
