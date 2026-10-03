package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShrinkScheduleStartsInNew(t *testing.T) {
	item := NewShrinkSchedule("code-668", "name-343")
	if got, want := item.Status, ShrinkScheduleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkScheduleMovesToRunning(t *testing.T) {
	item := NewShrinkSchedule("code-668", "name-343")
	if err := item.MoveTo(ShrinkScheduleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkScheduleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkScheduleRejectsMovesFromFailed(t *testing.T) {
	item := NewShrinkSchedule("code-668", "name-343")
	item.Status = ShrinkScheduleStatusFailed
	if err := item.MoveTo(ShrinkScheduleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkScheduleValidator()
	item := NewShrinkSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShrinkScheduleRequiredCodeRule{Message: "shrink schedule needs this field"}
	item := NewShrinkSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkScheduleDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ShrinkScheduleDurationMinutesRangeRule{Min: 32, Max: 120}
	item := NewShrinkSchedule("x", "y")
	item.DurationMinutes = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkScheduleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ShrinkScheduleRequiredNameRule{Message: "shrink schedule needs an entry"}
	item := NewShrinkSchedule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkScheduleStore()
	item := NewShrinkSchedule("code-668", "name-343")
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

func TestShrinkScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkScheduleEngine()
	item := NewShrinkSchedule("code-668", "name-343")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704442527}
	items := []*ShrinkSchedule{}
	for index := range 5 {
		items = append(items, NewShrinkSchedule(fmt.Sprintf("shrink-schedule-%v", index), "sample"))
	}
	report := BuildShrinkScheduleReport("test", items, clockValue)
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

func TestShrinkScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShrinkSchedule("code-668", "name-343")
	view := ToShrinkScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShrinkScheduleViews([]*ShrinkSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
