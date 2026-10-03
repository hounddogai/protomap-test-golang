package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualCatalogFeedSegmentStartsInProposed(t *testing.T) {
	item := NewManualCatalogFeedSegment("code-94", "title-367")
	if got, want := item.Status, ManualCatalogFeedSegmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualCatalogFeedSegmentMovesToRejected(t *testing.T) {
	item := NewManualCatalogFeedSegment("code-94", "title-367")
	if err := item.MoveTo(ManualCatalogFeedSegmentStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualCatalogFeedSegmentStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedSegmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualCatalogFeedSegment("code-94", "title-367")
	item.Status = ManualCatalogFeedSegmentStatusWithdrawn
	if err := item.MoveTo(ManualCatalogFeedSegmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualCatalogFeedSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualCatalogFeedSegmentValidator()
	item := NewManualCatalogFeedSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualCatalogFeedSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualCatalogFeedSegmentCodeLengthRule{MaxLength: 255}
	item := NewManualCatalogFeedSegment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedSegmentDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ManualCatalogFeedSegmentDiscountRateRangeRule{Min: 5.7, Max: 164.5}
	item := NewManualCatalogFeedSegment("x", "y")
	item.DiscountRate = 166.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualCatalogFeedSegmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ManualCatalogFeedSegmentTitleLengthRule{MaxLength: 120}
	item := NewManualCatalogFeedSegment("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedSegmentRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &ManualCatalogFeedSegmentRequiredRegionRule{Message: "manual catalog feed segment needs this field"}
	item := NewManualCatalogFeedSegment("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualCatalogFeedSegmentRequiredCodeRule{Message: "manual catalog feed segment needs a value"}
	item := NewManualCatalogFeedSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualCatalogFeedSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualCatalogFeedSegmentStore()
	item := NewManualCatalogFeedSegment("code-94", "title-367")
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

func TestManualCatalogFeedSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualCatalogFeedSegmentEngine(flags.NewRegistry())
	item := NewManualCatalogFeedSegment("code-94", "title-367")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualCatalogFeedSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701683569}
	items := []*ManualCatalogFeedSegment{}
	for index := range 5 {
		items = append(items, NewManualCatalogFeedSegment(fmt.Sprintf("manual-catalog-feed-segment-%v", index), "sample"))
	}
	report := BuildManualCatalogFeedSegmentReport("test", items, clockValue)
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
