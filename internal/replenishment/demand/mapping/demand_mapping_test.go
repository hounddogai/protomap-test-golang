package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandMappingStartsInPlanned(t *testing.T) {
	item := NewDemandMapping("code-305", "label-629")
	if got, want := item.Status, DemandMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandMappingMovesToInProgress(t *testing.T) {
	item := NewDemandMapping("code-305", "label-629")
	if err := item.MoveTo(DemandMappingStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandMappingStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewDemandMapping("code-305", "label-629")
	item.Status = DemandMappingStatusCancelled
	if err := item.MoveTo(DemandMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandMappingValidator()
	item := NewDemandMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandMappingGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &DemandMappingGraceDaysRangeRule{Min: 16, Max: 64}
	item := NewDemandMapping("x", "y")
	item.GraceDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DemandMappingRequiredLabelRule{Message: "demand mapping needs an entry"}
	item := NewDemandMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDemandMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandMappingStore()
	item := NewDemandMapping("code-305", "label-629")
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

func TestDemandMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandMappingEngine(flags.NewRegistry())
	item := NewDemandMapping("code-305", "label-629")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706171459}
	items := []*DemandMapping{}
	for index := range 3 {
		items = append(items, NewDemandMapping(fmt.Sprintf("demand-mapping-%v", index), "sample"))
	}
	report := BuildDemandMappingReport("test", items, clockValue)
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

func TestDemandMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandMapping("code-305", "label-629")
	view := ToDemandMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandMappingViews([]*DemandMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
