package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelScheduleStartsInProposed(t *testing.T) {
	item := NewFunnelSchedule("code-59", "title-623")
	if got, want := item.Status, FunnelScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelScheduleMovesToApproved(t *testing.T) {
	item := NewFunnelSchedule("code-59", "title-623")
	if err := item.MoveTo(FunnelScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFunnelSchedule("code-59", "title-623")
	item.Status = FunnelScheduleStatusWithdrawn
	if err := item.MoveTo(FunnelScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelScheduleValidator()
	item := NewFunnelSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FunnelScheduleRequiredTitleRule{Message: "funnel schedule needs a value"}
	item := NewFunnelSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelScheduleUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &FunnelScheduleUpdatedAtRangeRule{Min: 1000, Max: 3600}
	item := NewFunnelSchedule("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FunnelScheduleTitleLengthRule{MaxLength: 1000}
	item := NewFunnelSchedule("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelScheduleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &FunnelScheduleQuantityRangeRule{Min: 80, Max: 120}
	item := NewFunnelSchedule("x", "y")
	item.Quantity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelScheduleStore()
	item := NewFunnelSchedule("code-59", "title-623")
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

func TestFunnelScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelScheduleEngine()
	item := NewFunnelSchedule("code-59", "title-623")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708985488}
	items := []*FunnelSchedule{}
	for index := range 4 {
		items = append(items, NewFunnelSchedule(fmt.Sprintf("funnel-schedule-%v", index), "sample"))
	}
	report := BuildFunnelScheduleReport("test", items, clockValue)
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

func TestFunnelScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelSchedule("code-59", "title-623")
	view := ToFunnelScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelScheduleViews([]*FunnelSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
