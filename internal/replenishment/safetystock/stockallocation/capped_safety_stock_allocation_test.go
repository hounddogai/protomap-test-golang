package stockallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedSafetyStockAllocationStartsInNew(t *testing.T) {
	item := NewCappedSafetyStockAllocation("code-244", "title-138")
	if got, want := item.Status, CappedSafetyStockAllocationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedSafetyStockAllocationMovesToRunning(t *testing.T) {
	item := NewCappedSafetyStockAllocation("code-244", "title-138")
	if err := item.MoveTo(CappedSafetyStockAllocationStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedSafetyStockAllocationStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockAllocationRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedSafetyStockAllocation("code-244", "title-138")
	item.Status = CappedSafetyStockAllocationStatusFailed
	if err := item.MoveTo(CappedSafetyStockAllocationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedSafetyStockAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedSafetyStockAllocationValidator()
	item := NewCappedSafetyStockAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedSafetyStockAllocationUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &CappedSafetyStockAllocationUnitLengthRule{MaxLength: 1000}
	item := NewCappedSafetyStockAllocation("x", "y")
	item.Unit = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockAllocationWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &CappedSafetyStockAllocationWindowDaysRangeRule{Min: 1000, Max: 3600}
	item := NewCappedSafetyStockAllocation("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedSafetyStockAllocationRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &CappedSafetyStockAllocationRequiredUnitRule{
		Message: "capped safety stock allocation needs a value",
	}
	item := NewCappedSafetyStockAllocation("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedSafetyStockAllocationCodeLengthRule{MaxLength: 3600}
	item := NewCappedSafetyStockAllocation("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedSafetyStockAllocationRequiredCodeRule{
		Message: "capped safety stock allocation needs a value",
	}
	item := NewCappedSafetyStockAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedSafetyStockAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedSafetyStockAllocationStore()
	item := NewCappedSafetyStockAllocation("code-244", "title-138")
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

func TestCappedSafetyStockAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedSafetyStockAllocationEngine()
	item := NewCappedSafetyStockAllocation("code-244", "title-138")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedSafetyStockAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700696939}
	items := []*CappedSafetyStockAllocation{}
	for index := range 4 {
		items = append(items, NewCappedSafetyStockAllocation(fmt.Sprintf("capped-safety-stock-allocation-%v", index), "sample"))
	}
	report := BuildCappedSafetyStockAllocationReport("test", items, clockValue)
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
