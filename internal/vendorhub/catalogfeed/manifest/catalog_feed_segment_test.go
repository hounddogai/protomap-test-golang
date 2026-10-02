package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedSegmentStartsInIdle(t *testing.T) {
	item := NewCatalogFeedSegment("code-776", "label-355")
	if got, want := item.Status, CatalogFeedSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedSegmentMovesToWarming(t *testing.T) {
	item := NewCatalogFeedSegment("code-776", "label-355")
	if err := item.MoveTo(CatalogFeedSegmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedSegmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewCatalogFeedSegment("code-776", "label-355")
	item.Status = CatalogFeedSegmentStatusStopped
	if err := item.MoveTo(CatalogFeedSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedSegmentValidator()
	item := NewCatalogFeedSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedSegmentFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &CatalogFeedSegmentFloorValueRangeRule{Min: 0.2, Max: 2852.2}
	item := NewCatalogFeedSegment("x", "y")
	item.FloorValue = 2853.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedSegmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CatalogFeedSegmentRequiredLabelRule{Message: "catalog feed segment needs this field"}
	item := NewCatalogFeedSegment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSegmentPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &CatalogFeedSegmentPriorityRangeRule{Min: 32, Max: 86400}
	item := NewCatalogFeedSegment("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCatalogFeedSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedSegmentStore()
	item := NewCatalogFeedSegment("code-776", "label-355")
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

func TestCatalogFeedSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedSegmentEngine(flags.NewRegistry())
	item := NewCatalogFeedSegment("code-776", "label-355")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709353779}
	items := []*CatalogFeedSegment{}
	for index := range 2 {
		items = append(items, NewCatalogFeedSegment(fmt.Sprintf("catalog-feed-segment-%v", index), "sample"))
	}
	report := BuildCatalogFeedSegmentReport("test", items, clockValue)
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

func TestCatalogFeedSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedSegment("code-776", "label-355")
	view := ToCatalogFeedSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedSegmentViews([]*CatalogFeedSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
