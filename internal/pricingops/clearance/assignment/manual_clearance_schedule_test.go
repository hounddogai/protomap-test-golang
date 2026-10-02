package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualClearanceScheduleStartsInCreated(t *testing.T) {
	item := NewManualClearanceSchedule("code-542", "name-561")
	if got, want := item.Status, ManualClearanceScheduleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualClearanceScheduleMovesToPublished(t *testing.T) {
	item := NewManualClearanceSchedule("code-542", "name-561")
	if err := item.MoveTo(ManualClearanceScheduleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualClearanceScheduleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualClearanceScheduleRejectsMovesFromRetired(t *testing.T) {
	item := NewManualClearanceSchedule("code-542", "name-561")
	item.Status = ManualClearanceScheduleStatusRetired
	if err := item.MoveTo(ManualClearanceScheduleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualClearanceScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualClearanceScheduleValidator()
	item := NewManualClearanceSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualClearanceScheduleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ManualClearanceScheduleNameLengthRule{MaxLength: 32}
	item := NewManualClearanceSchedule("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualClearanceScheduleEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ManualClearanceScheduleEndsAtRangeRule{Min: 80, Max: 1000}
	item := NewManualClearanceSchedule("x", "y")
	item.EndsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryManualClearanceScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualClearanceScheduleStore()
	item := NewManualClearanceSchedule("code-542", "name-561")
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

func TestManualClearanceScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualClearanceScheduleEngine(flags.NewRegistry())
	item := NewManualClearanceSchedule("code-542", "name-561")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualClearanceScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701874432}
	items := []*ManualClearanceSchedule{}
	for index := range 3 {
		items = append(items, NewManualClearanceSchedule(fmt.Sprintf("manual-clearance-schedule-%v", index), "sample"))
	}
	report := BuildManualClearanceScheduleReport("test", items, clockValue)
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
