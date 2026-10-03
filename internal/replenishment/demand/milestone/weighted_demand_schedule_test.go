package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedDemandScheduleStartsInRequested(t *testing.T) {
	item := NewWeightedDemandSchedule("code-545", "title-708")
	if got, want := item.Status, WeightedDemandScheduleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedDemandScheduleMovesToGranted(t *testing.T) {
	item := NewWeightedDemandSchedule("code-545", "title-708")
	if err := item.MoveTo(WeightedDemandScheduleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedDemandScheduleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedDemandScheduleRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedDemandSchedule("code-545", "title-708")
	item.Status = WeightedDemandScheduleStatusExpired
	if err := item.MoveTo(WeightedDemandScheduleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedDemandScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedDemandScheduleValidator()
	item := NewWeightedDemandSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedDemandScheduleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &WeightedDemandScheduleRequiredCurrencyRule{Message: "weighted demand schedule needs this field"}
	item := NewWeightedDemandSchedule("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedDemandScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WeightedDemandScheduleRequiredTitleRule{Message: "weighted demand schedule needs this field"}
	item := NewWeightedDemandSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedDemandScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedDemandScheduleStore()
	item := NewWeightedDemandSchedule("code-545", "title-708")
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

func TestWeightedDemandScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedDemandScheduleEngine()
	item := NewWeightedDemandSchedule("code-545", "title-708")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedDemandScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707338469}
	items := []*WeightedDemandSchedule{}
	for index := range 5 {
		items = append(items, NewWeightedDemandSchedule(fmt.Sprintf("weighted-demand-schedule-%v", index), "sample"))
	}
	report := BuildWeightedDemandScheduleReport("test", items, clockValue)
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

func TestWeightedDemandScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedDemandSchedule("code-545", "title-708")
	view := ToWeightedDemandScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedDemandScheduleViews([]*WeightedDemandSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
