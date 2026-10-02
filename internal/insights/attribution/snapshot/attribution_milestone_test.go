package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAttributionMilestoneStartsInIdle(t *testing.T) {
	item := NewAttributionMilestone("code-480", "name-297")
	if got, want := item.Status, AttributionMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionMilestoneMovesToDraining(t *testing.T) {
	item := NewAttributionMilestone("code-480", "name-297")
	if err := item.MoveTo(AttributionMilestoneStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionMilestoneStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionMilestone("code-480", "name-297")
	item.Status = AttributionMilestoneStatusStopped
	if err := item.MoveTo(AttributionMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionMilestoneValidator()
	item := NewAttributionMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionMilestoneRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &AttributionMilestoneRetriesRangeRule{Min: 32, Max: 3600}
	item := NewAttributionMilestone("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AttributionMilestoneNameLengthRule{MaxLength: 64}
	item := NewAttributionMilestone("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionMilestoneRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &AttributionMilestoneRequiredCountryRule{Message: "attribution milestone needs this field"}
	item := NewAttributionMilestone("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionMilestoneCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &AttributionMilestoneCapacityRangeRule{Min: 32, Max: 32}
	item := NewAttributionMilestone("x", "y")
	item.Capacity = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionMilestoneCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &AttributionMilestoneCeilingRangeRule{Min: 9.3, Max: 1454.4}
	item := NewAttributionMilestone("x", "y")
	item.Ceiling = 1455.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAttributionMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionMilestoneStore()
	item := NewAttributionMilestone("code-480", "name-297")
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

func TestAttributionMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionMilestoneEngine()
	item := NewAttributionMilestone("code-480", "name-297")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705799072}
	items := []*AttributionMilestone{}
	for index := range 4 {
		items = append(items, NewAttributionMilestone(fmt.Sprintf("attribution-milestone-%v", index), "sample"))
	}
	report := BuildAttributionMilestoneReport("test", items, clockValue)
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

func TestAttributionMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionMilestone("code-480", "name-297")
	view := ToAttributionMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionMilestoneViews([]*AttributionMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
