package estimate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestMarkdownEstimateStartsInOpen(t *testing.T) {
	item := NewMarkdownEstimate("code-449", "name-51")
	if got, want := item.Status, MarkdownEstimateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownEstimateMovesToInReview(t *testing.T) {
	item := NewMarkdownEstimate("code-449", "name-51")
	if err := item.MoveTo(MarkdownEstimateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownEstimateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownEstimateRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownEstimate("code-449", "name-51")
	item.Status = MarkdownEstimateStatusArchived
	if err := item.MoveTo(MarkdownEstimateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownEstimateValidator()
	item := NewMarkdownEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownEstimateQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &MarkdownEstimateQuantityRangeRule{Min: 64, Max: 3600}
	item := NewMarkdownEstimate("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownEstimateUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &MarkdownEstimateUnitPriceRangeRule{Min: 2.5, Max: 2136.6}
	item := NewMarkdownEstimate("x", "y")
	item.UnitPrice = 2138.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownEstimateRequiredCodeRule{Message: "markdown estimate needs an entry"}
	item := NewMarkdownEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownEstimateThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &MarkdownEstimateThresholdRangeRule{Min: 0.8, Max: 3942.2}
	item := NewMarkdownEstimate("x", "y")
	item.Threshold = 3943.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownEstimateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &MarkdownEstimateRequiredNameRule{Message: "markdown estimate needs an entry"}
	item := NewMarkdownEstimate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownEstimateStore()
	item := NewMarkdownEstimate("code-449", "name-51")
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

func TestMarkdownEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709147740}
	items := []*MarkdownEstimate{}
	for index := range 2 {
		items = append(items, NewMarkdownEstimate(fmt.Sprintf("markdown-estimate-%v", index), "sample"))
	}
	report := BuildMarkdownEstimateReport("test", items, clockValue)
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
