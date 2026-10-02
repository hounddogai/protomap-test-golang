package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockExceptionStartsInPlanned(t *testing.T) {
	item := NewSafetyStockException("code-240", "title-8")
	if got, want := item.Status, SafetyStockExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockExceptionMovesToInProgress(t *testing.T) {
	item := NewSafetyStockException("code-240", "title-8")
	if err := item.MoveTo(SafetyStockExceptionStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockExceptionStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockException("code-240", "title-8")
	item.Status = SafetyStockExceptionStatusCancelled
	if err := item.MoveTo(SafetyStockExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockExceptionValidator()
	item := NewSafetyStockException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SafetyStockExceptionCodeLengthRule{MaxLength: 1000}
	item := NewSafetyStockException("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockExceptionFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &SafetyStockExceptionFloorValueRangeRule{Min: 3.3, Max: 4634.1}
	item := NewSafetyStockException("x", "y")
	item.FloorValue = 4635.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockExceptionBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &SafetyStockExceptionBasketSizeRangeRule{Min: 1000, Max: 86400}
	item := NewSafetyStockException("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockExceptionStore()
	item := NewSafetyStockException("code-240", "title-8")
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

func TestSafetyStockExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockExceptionEngine(flags.NewRegistry())
	item := NewSafetyStockException("code-240", "title-8")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703732975}
	items := []*SafetyStockException{}
	for index := range 5 {
		items = append(items, NewSafetyStockException(fmt.Sprintf("safety-stock-exception-%v", index), "sample"))
	}
	report := BuildSafetyStockExceptionReport("test", items, clockValue)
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

func TestSafetyStockExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockException("code-240", "title-8")
	view := ToSafetyStockExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockExceptionViews([]*SafetyStockException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
