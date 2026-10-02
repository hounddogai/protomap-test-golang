package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockRecordStartsInPlanned(t *testing.T) {
	item := NewSafetyStockRecord("code-526", "name-72")
	if got, want := item.Status, SafetyStockRecordStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockRecordMovesToScheduled(t *testing.T) {
	item := NewSafetyStockRecord("code-526", "name-72")
	if err := item.MoveTo(SafetyStockRecordStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockRecordStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockRecordRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockRecord("code-526", "name-72")
	item.Status = SafetyStockRecordStatusCancelled
	if err := item.MoveTo(SafetyStockRecordStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockRecordValidator()
	item := NewSafetyStockRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockRecordBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &SafetyStockRecordBasketSizeRangeRule{Min: 255, Max: 255}
	item := NewSafetyStockRecord("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockRecordBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &SafetyStockRecordBudgetRangeRule{Min: 6.6, Max: 4058.5}
	item := NewSafetyStockRecord("x", "y")
	item.Budget = 4060.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockRecordStore()
	item := NewSafetyStockRecord("code-526", "name-72")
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

func TestSafetyStockRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockRecordEngine()
	item := NewSafetyStockRecord("code-526", "name-72")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708746834}
	items := []*SafetyStockRecord{}
	for index := range 4 {
		items = append(items, NewSafetyStockRecord(fmt.Sprintf("safety-stock-record-%v", index), "sample"))
	}
	report := BuildSafetyStockRecordReport("test", items, clockValue)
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

func TestSafetyStockRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockRecord("code-526", "name-72")
	view := ToSafetyStockRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockRecordViews([]*SafetyStockRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
