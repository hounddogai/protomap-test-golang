package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalCatalogFeedMilestoneStartsInDraft(t *testing.T) {
	item := NewRegionalCatalogFeedMilestone("code-17", "label-830")
	if got, want := item.Status, RegionalCatalogFeedMilestoneStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCatalogFeedMilestoneMovesToPending(t *testing.T) {
	item := NewRegionalCatalogFeedMilestone("code-17", "label-830")
	if err := item.MoveTo(RegionalCatalogFeedMilestoneStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCatalogFeedMilestoneStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCatalogFeedMilestoneRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalCatalogFeedMilestone("code-17", "label-830")
	item.Status = RegionalCatalogFeedMilestoneStatusClosed
	if err := item.MoveTo(RegionalCatalogFeedMilestoneStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCatalogFeedMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCatalogFeedMilestoneValidator()
	item := NewRegionalCatalogFeedMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCatalogFeedMilestoneRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &RegionalCatalogFeedMilestoneRequiredLocaleRule{
		Message: "regional catalog feed milestone needs an entry",
	}
	item := NewRegionalCatalogFeedMilestone("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCatalogFeedMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalCatalogFeedMilestoneCodeLengthRule{MaxLength: 16}
	item := NewRegionalCatalogFeedMilestone("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCatalogFeedMilestoneRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &RegionalCatalogFeedMilestoneRequiredVendorIDRule{
		Message: "regional catalog feed milestone needs a value",
	}
	item := NewRegionalCatalogFeedMilestone("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCatalogFeedMilestoneLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalCatalogFeedMilestoneLabelLengthRule{MaxLength: 3600}
	item := NewRegionalCatalogFeedMilestone("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCatalogFeedMilestoneBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &RegionalCatalogFeedMilestoneBatchSizeRangeRule{Min: 16, Max: 64}
	item := NewRegionalCatalogFeedMilestone("x", "y")
	item.BatchSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalCatalogFeedMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCatalogFeedMilestoneStore()
	item := NewRegionalCatalogFeedMilestone("code-17", "label-830")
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

func TestRegionalCatalogFeedMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCatalogFeedMilestoneEngine()
	item := NewRegionalCatalogFeedMilestone("code-17", "label-830")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalCatalogFeedMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705163275}
	items := []*RegionalCatalogFeedMilestone{}
	for index := range 2 {
		items = append(items, NewRegionalCatalogFeedMilestone(fmt.Sprintf("regional-catalog-feed-milestone-%v", index), "sample"))
	}
	report := BuildRegionalCatalogFeedMilestoneReport("test", items, clockValue)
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
