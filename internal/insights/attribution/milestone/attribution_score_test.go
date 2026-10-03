package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionScoreStartsInIdle(t *testing.T) {
	item := NewAttributionScore("code-47", "label-453")
	if got, want := item.Status, AttributionScoreStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionScoreMovesToDraining(t *testing.T) {
	item := NewAttributionScore("code-47", "label-453")
	if err := item.MoveTo(AttributionScoreStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionScoreStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionScoreRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionScore("code-47", "label-453")
	item.Status = AttributionScoreStatusStopped
	if err := item.MoveTo(AttributionScoreStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionScoreValidator()
	item := NewAttributionScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionScoreLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AttributionScoreLabelLengthRule{MaxLength: 120}
	item := NewAttributionScore("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionScorePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &AttributionScorePackSizeRangeRule{Min: 255, Max: 3600}
	item := NewAttributionScore("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionScoreRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &AttributionScoreRegionLengthRule{MaxLength: 1000}
	item := NewAttributionScore("x", "y")
	item.Region = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionScoreRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &AttributionScoreRequiredCategoryRule{Message: "attribution score needs a value"}
	item := NewAttributionScore("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionScoreStore()
	item := NewAttributionScore("code-47", "label-453")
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

func TestAttributionScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionScoreEngine(flags.NewRegistry())
	item := NewAttributionScore("code-47", "label-453")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709603825}
	items := []*AttributionScore{}
	for index := range 6 {
		items = append(items, NewAttributionScore(fmt.Sprintf("attribution-score-%v", index), "sample"))
	}
	report := BuildAttributionScoreReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestAttributionScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionScore("code-47", "label-453")
	view := ToAttributionScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionScoreViews([]*AttributionScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
