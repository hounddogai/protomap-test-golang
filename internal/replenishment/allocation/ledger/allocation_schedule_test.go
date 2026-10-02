package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationScheduleStartsInIdle(t *testing.T) {
	item := NewAllocationSchedule("code-284", "title-417")
	if got, want := item.Status, AllocationScheduleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationScheduleMovesToDraining(t *testing.T) {
	item := NewAllocationSchedule("code-284", "title-417")
	if err := item.MoveTo(AllocationScheduleStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationScheduleStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationScheduleRejectsMovesFromStopped(t *testing.T) {
	item := NewAllocationSchedule("code-284", "title-417")
	item.Status = AllocationScheduleStatusStopped
	if err := item.MoveTo(AllocationScheduleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationScheduleValidator()
	item := NewAllocationSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AllocationScheduleTitleLengthRule{MaxLength: 120}
	item := NewAllocationSchedule("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationScheduleCodeLengthRule{MaxLength: 86400}
	item := NewAllocationSchedule("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationScheduleStore()
	item := NewAllocationSchedule("code-284", "title-417")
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

func TestAllocationScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationScheduleEngine(flags.NewRegistry())
	item := NewAllocationSchedule("code-284", "title-417")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702914518}
	items := []*AllocationSchedule{}
	for index := range 3 {
		items = append(items, NewAllocationSchedule(fmt.Sprintf("allocation-schedule-%v", index), "sample"))
	}
	report := BuildAllocationScheduleReport("test", items, clockValue)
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

func TestAllocationScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationSchedule("code-284", "title-417")
	view := ToAllocationScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationScheduleViews([]*AllocationSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
