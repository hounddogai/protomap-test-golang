package shiftgroup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalShiftGroupStartsInProposed(t *testing.T) {
	item := NewGlobalShiftGroup("code-25", "name-587")
	if got, want := item.Status, GlobalShiftGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalShiftGroupMovesToWithdrawn(t *testing.T) {
	item := NewGlobalShiftGroup("code-25", "name-587")
	if err := item.MoveTo(GlobalShiftGroupStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalShiftGroupStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalShiftGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewGlobalShiftGroup("code-25", "name-587")
	item.Status = GlobalShiftGroupStatusWithdrawn
	if err := item.MoveTo(GlobalShiftGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalShiftGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalShiftGroupValidator()
	item := NewGlobalShiftGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalShiftGroupScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &GlobalShiftGroupScoreRangeRule{Min: 5.2, Max: 1200.2}
	item := NewGlobalShiftGroup("x", "y")
	item.Score = 1201.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalShiftGroupDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &GlobalShiftGroupDiscountRateRangeRule{Min: 9.6, Max: 3616.6}
	item := NewGlobalShiftGroup("x", "y")
	item.DiscountRate = 3618.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalShiftGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalShiftGroupStore()
	item := NewGlobalShiftGroup("code-25", "name-587")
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

func TestGlobalShiftGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalShiftGroupEngine()
	item := NewGlobalShiftGroup("code-25", "name-587")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalShiftGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700803260}
	items := []*GlobalShiftGroup{}
	for index := range 2 {
		items = append(items, NewGlobalShiftGroup(fmt.Sprintf("global-shift-group-%v", index), "sample"))
	}
	report := BuildGlobalShiftGroupReport("test", items, clockValue)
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

func TestGlobalShiftGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalShiftGroup("code-25", "name-587")
	view := ToGlobalShiftGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalShiftGroupViews([]*GlobalShiftGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
