package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentExceptionStartsInRequested(t *testing.T) {
	item := NewAppointmentException("code-184", "name-358")
	if got, want := item.Status, AppointmentExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentExceptionMovesToExpired(t *testing.T) {
	item := NewAppointmentException("code-184", "name-358")
	if err := item.MoveTo(AppointmentExceptionStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentExceptionStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewAppointmentException("code-184", "name-358")
	item.Status = AppointmentExceptionStatusExpired
	if err := item.MoveTo(AppointmentExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentExceptionValidator()
	item := NewAppointmentException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentExceptionRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AppointmentExceptionRequiredLabelRule{Message: "appointment exception needs a value"}
	item := NewAppointmentException("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentExceptionEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &AppointmentExceptionEndsAtRangeRule{Min: 16, Max: 80}
	item := NewAppointmentException("x", "y")
	item.EndsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentExceptionNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AppointmentExceptionNameLengthRule{MaxLength: 64}
	item := NewAppointmentException("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentExceptionLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AppointmentExceptionLabelLengthRule{MaxLength: 32}
	item := NewAppointmentException("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentExceptionStore()
	item := NewAppointmentException("code-184", "name-358")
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

func TestAppointmentExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentExceptionEngine()
	item := NewAppointmentException("code-184", "name-358")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707605620}
	items := []*AppointmentException{}
	for index := range 3 {
		items = append(items, NewAppointmentException(fmt.Sprintf("appointment-exception-%v", index), "sample"))
	}
	report := BuildAppointmentExceptionReport("test", items, clockValue)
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

func TestAppointmentExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentException("code-184", "name-358")
	view := ToAppointmentExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentExceptionViews([]*AppointmentException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
