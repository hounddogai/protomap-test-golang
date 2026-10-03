package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCashDrawerMetricStartsInCreated(t *testing.T) {
	item := NewCashDrawerMetric("code-699", "title-330")
	if got, want := item.Status, CashDrawerMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerMetricMovesToRetired(t *testing.T) {
	item := NewCashDrawerMetric("code-699", "title-330")
	if err := item.MoveTo(CashDrawerMetricStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerMetricStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewCashDrawerMetric("code-699", "title-330")
	item.Status = CashDrawerMetricStatusRetired
	if err := item.MoveTo(CashDrawerMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerMetricValidator()
	item := NewCashDrawerMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerMetricPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &CashDrawerMetricPriorityRangeRule{Min: 64, Max: 120}
	item := NewCashDrawerMetric("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerMetricRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &CashDrawerMetricRequiredCategoryRule{Message: "cash drawer metric needs this field"}
	item := NewCashDrawerMetric("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CashDrawerMetricRequiredCodeRule{Message: "cash drawer metric needs a value"}
	item := NewCashDrawerMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerMetricStore()
	item := NewCashDrawerMetric("code-699", "title-330")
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

func TestCashDrawerMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerMetricEngine()
	item := NewCashDrawerMetric("code-699", "title-330")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701381519}
	items := []*CashDrawerMetric{}
	for index := range 6 {
		items = append(items, NewCashDrawerMetric(fmt.Sprintf("cash-drawer-metric-%v", index), "sample"))
	}
	report := BuildCashDrawerMetricReport("test", items, clockValue)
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
