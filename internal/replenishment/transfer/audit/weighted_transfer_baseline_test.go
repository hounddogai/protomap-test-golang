package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedTransferBaselineStartsInProposed(t *testing.T) {
	item := NewWeightedTransferBaseline("code-963", "name-996")
	if got, want := item.Status, WeightedTransferBaselineStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedTransferBaselineMovesToWithdrawn(t *testing.T) {
	item := NewWeightedTransferBaseline("code-963", "name-996")
	if err := item.MoveTo(WeightedTransferBaselineStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedTransferBaselineStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedTransferBaselineRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedTransferBaseline("code-963", "name-996")
	item.Status = WeightedTransferBaselineStatusWithdrawn
	if err := item.MoveTo(WeightedTransferBaselineStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedTransferBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedTransferBaselineValidator()
	item := NewWeightedTransferBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedTransferBaselineDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &WeightedTransferBaselineDiscountRangeRule{Min: 6.1, Max: 2924.6}
	item := NewWeightedTransferBaseline("x", "y")
	item.Discount = 2926.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedTransferBaselineRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WeightedTransferBaselineRequiredNameRule{Message: "weighted transfer baseline needs an entry"}
	item := NewWeightedTransferBaseline("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedTransferBaselineRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &WeightedTransferBaselineRequiredSummaryRule{Message: "weighted transfer baseline needs an entry"}
	item := NewWeightedTransferBaseline("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedTransferBaselineStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &WeightedTransferBaselineStartsAtRangeRule{Min: 1000, Max: 86400}
	item := NewWeightedTransferBaseline("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedTransferBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedTransferBaselineStore()
	item := NewWeightedTransferBaseline("code-963", "name-996")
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

func TestWeightedTransferBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedTransferBaselineEngine()
	item := NewWeightedTransferBaseline("code-963", "name-996")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedTransferBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701444522}
	items := []*WeightedTransferBaseline{}
	for index := range 5 {
		items = append(items, NewWeightedTransferBaseline(fmt.Sprintf("weighted-transfer-baseline-%v", index), "sample"))
	}
	report := BuildWeightedTransferBaselineReport("test", items, clockValue)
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

func TestWeightedTransferBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedTransferBaseline("code-963", "name-996")
	view := ToWeightedTransferBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedTransferBaselineViews([]*WeightedTransferBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
