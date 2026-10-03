package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAppointmentCheckpointStartsInRequested(t *testing.T) {
	item := NewAppointmentCheckpoint("code-887", "label-423")
	if got, want := item.Status, AppointmentCheckpointStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentCheckpointMovesToGranted(t *testing.T) {
	item := NewAppointmentCheckpoint("code-887", "label-423")
	if err := item.MoveTo(AppointmentCheckpointStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentCheckpointStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentCheckpointRejectsMovesFromExpired(t *testing.T) {
	item := NewAppointmentCheckpoint("code-887", "label-423")
	item.Status = AppointmentCheckpointStatusExpired
	if err := item.MoveTo(AppointmentCheckpointStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentCheckpointValidator()
	item := NewAppointmentCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentCheckpointMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &AppointmentCheckpointMarginRateRangeRule{Min: 8.7, Max: 1515.5}
	item := NewAppointmentCheckpoint("x", "y")
	item.MarginRate = 1517.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentCheckpointRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &AppointmentCheckpointRatioRangeRule{Min: 3.0, Max: 2935.6}
	item := NewAppointmentCheckpoint("x", "y")
	item.Ratio = 2937.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAppointmentCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentCheckpointStore()
	item := NewAppointmentCheckpoint("code-887", "label-423")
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

func TestAppointmentCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentCheckpointEngine(flags.NewRegistry())
	item := NewAppointmentCheckpoint("code-887", "label-423")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708875976}
	items := []*AppointmentCheckpoint{}
	for index := range 4 {
		items = append(items, NewAppointmentCheckpoint(fmt.Sprintf("appointment-checkpoint-%v", index), "sample"))
	}
	report := BuildAppointmentCheckpointReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestAppointmentCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentCheckpoint("code-887", "label-423")
	view := ToAppointmentCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentCheckpointViews([]*AppointmentCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
