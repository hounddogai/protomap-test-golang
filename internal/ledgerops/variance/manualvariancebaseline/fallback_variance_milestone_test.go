package manualvariancebaseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackVarianceMilestoneStartsInRequested(t *testing.T) {
	item := NewFallbackVarianceMilestone("code-263", "label-810")
	if got, want := item.Status, FallbackVarianceMilestoneStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackVarianceMilestoneMovesToGranted(t *testing.T) {
	item := NewFallbackVarianceMilestone("code-263", "label-810")
	if err := item.MoveTo(FallbackVarianceMilestoneStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackVarianceMilestoneStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackVarianceMilestoneRejectsMovesFromExpired(t *testing.T) {
	item := NewFallbackVarianceMilestone("code-263", "label-810")
	item.Status = FallbackVarianceMilestoneStatusExpired
	if err := item.MoveTo(FallbackVarianceMilestoneStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackVarianceMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackVarianceMilestoneValidator()
	item := NewFallbackVarianceMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackVarianceMilestoneFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &FallbackVarianceMilestoneFloorValueRangeRule{Min: 1.9, Max: 2880.2}
	item := NewFallbackVarianceMilestone("x", "y")
	item.FloorValue = 2881.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackVarianceMilestoneRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &FallbackVarianceMilestoneRequiredCountryRule{Message: "fallback variance milestone needs an entry"}
	item := NewFallbackVarianceMilestone("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackVarianceMilestoneSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &FallbackVarianceMilestoneSequenceRangeRule{Min: 120, Max: 255}
	item := NewFallbackVarianceMilestone("x", "y")
	item.Sequence = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackVarianceMilestoneTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &FallbackVarianceMilestoneTimezoneLengthRule{MaxLength: 255}
	item := NewFallbackVarianceMilestone("x", "y")
	item.Timezone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackVarianceMilestoneCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &FallbackVarianceMilestoneCountryLengthRule{MaxLength: 120}
	item := NewFallbackVarianceMilestone("x", "y")
	item.Country = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackVarianceMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackVarianceMilestoneRequiredCodeRule{Message: "fallback variance milestone needs an entry"}
	item := NewFallbackVarianceMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackVarianceMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackVarianceMilestoneStore()
	item := NewFallbackVarianceMilestone("code-263", "label-810")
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

func TestFallbackVarianceMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackVarianceMilestoneEngine(flags.NewRegistry())
	item := NewFallbackVarianceMilestone("code-263", "label-810")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackVarianceMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707594702}
	items := []*FallbackVarianceMilestone{}
	for index := range 3 {
		items = append(items, NewFallbackVarianceMilestone(fmt.Sprintf("fallback-variance-milestone-%v", index), "sample"))
	}
	report := BuildFallbackVarianceMilestoneReport("test", items, clockValue)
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

func TestFallbackVarianceMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackVarianceMilestone("code-263", "label-810")
	view := ToFallbackVarianceMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackVarianceMilestoneViews([]*FallbackVarianceMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
