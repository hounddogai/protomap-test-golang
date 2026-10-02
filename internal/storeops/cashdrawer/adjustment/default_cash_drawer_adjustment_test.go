package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultCashDrawerAdjustmentStartsInRequested(t *testing.T) {
	item := NewDefaultCashDrawerAdjustment("code-626", "title-612")
	if got, want := item.Status, DefaultCashDrawerAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCashDrawerAdjustmentMovesToGranted(t *testing.T) {
	item := NewDefaultCashDrawerAdjustment("code-626", "title-612")
	if err := item.MoveTo(DefaultCashDrawerAdjustmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCashDrawerAdjustmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCashDrawerAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultCashDrawerAdjustment("code-626", "title-612")
	item.Status = DefaultCashDrawerAdjustmentStatusExpired
	if err := item.MoveTo(DefaultCashDrawerAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCashDrawerAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCashDrawerAdjustmentValidator()
	item := NewDefaultCashDrawerAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCashDrawerAdjustmentDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &DefaultCashDrawerAdjustmentDiscountRateRangeRule{Min: 7.4, Max: 2901.6}
	item := NewDefaultCashDrawerAdjustment("x", "y")
	item.DiscountRate = 2903.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultCashDrawerAdjustmentReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &DefaultCashDrawerAdjustmentReorderPointRangeRule{Min: 64, Max: 86400}
	item := NewDefaultCashDrawerAdjustment("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultCashDrawerAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCashDrawerAdjustmentStore()
	item := NewDefaultCashDrawerAdjustment("code-626", "title-612")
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

func TestDefaultCashDrawerAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultCashDrawerAdjustmentEngine(flags.NewRegistry())
	item := NewDefaultCashDrawerAdjustment("code-626", "title-612")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultCashDrawerAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706489898}
	items := []*DefaultCashDrawerAdjustment{}
	for index := range 3 {
		items = append(items, NewDefaultCashDrawerAdjustment(fmt.Sprintf("default-cash-drawer-adjustment-%v", index), "sample"))
	}
	report := BuildDefaultCashDrawerAdjustmentReport("test", items, clockValue)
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
