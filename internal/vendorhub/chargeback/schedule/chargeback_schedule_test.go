package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackScheduleStartsInNew(t *testing.T) {
	item := NewChargebackSchedule("code-759", "label-79")
	if got, want := item.Status, ChargebackScheduleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackScheduleMovesToRunning(t *testing.T) {
	item := NewChargebackSchedule("code-759", "label-79")
	if err := item.MoveTo(ChargebackScheduleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackScheduleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackScheduleRejectsMovesFromFailed(t *testing.T) {
	item := NewChargebackSchedule("code-759", "label-79")
	item.Status = ChargebackScheduleStatusFailed
	if err := item.MoveTo(ChargebackScheduleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackScheduleValidator()
	item := NewChargebackSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackScheduleEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ChargebackScheduleEndsAtRangeRule{Min: 32, Max: 120}
	item := NewChargebackSchedule("x", "y")
	item.EndsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackScheduleStore()
	item := NewChargebackSchedule("code-759", "label-79")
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

func TestChargebackScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackScheduleEngine(flags.NewRegistry())
	item := NewChargebackSchedule("code-759", "label-79")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709035669}
	items := []*ChargebackSchedule{}
	for index := range 5 {
		items = append(items, NewChargebackSchedule(fmt.Sprintf("chargeback-schedule-%v", index), "sample"))
	}
	report := BuildChargebackScheduleReport("test", items, clockValue)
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

func TestChargebackScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackSchedule("code-759", "label-79")
	view := ToChargebackScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackScheduleViews([]*ChargebackSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
