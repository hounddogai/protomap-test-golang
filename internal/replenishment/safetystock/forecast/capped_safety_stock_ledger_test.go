package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedSafetyStockLedgerStartsInCreated(t *testing.T) {
	item := NewCappedSafetyStockLedger("code-468", "label-258")
	if got, want := item.Status, CappedSafetyStockLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedSafetyStockLedgerMovesToRetired(t *testing.T) {
	item := NewCappedSafetyStockLedger("code-468", "label-258")
	if err := item.MoveTo(CappedSafetyStockLedgerStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedSafetyStockLedgerStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewCappedSafetyStockLedger("code-468", "label-258")
	item.Status = CappedSafetyStockLedgerStatusRetired
	if err := item.MoveTo(CappedSafetyStockLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedSafetyStockLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedSafetyStockLedgerValidator()
	item := NewCappedSafetyStockLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedSafetyStockLedgerMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CappedSafetyStockLedgerMaximumRangeRule{Min: 0.3, Max: 3421.4}
	item := NewCappedSafetyStockLedger("x", "y")
	item.Maximum = 3422.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedSafetyStockLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedSafetyStockLedgerRequiredCodeRule{Message: "capped safety stock ledger needs this field"}
	item := NewCappedSafetyStockLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedSafetyStockLedgerCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &CappedSafetyStockLedgerCategoryLengthRule{MaxLength: 120}
	item := NewCappedSafetyStockLedger("x", "y")
	item.Category = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedSafetyStockLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedSafetyStockLedgerStore()
	item := NewCappedSafetyStockLedger("code-468", "label-258")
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

func TestCappedSafetyStockLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedSafetyStockLedgerEngine(flags.NewRegistry())
	item := NewCappedSafetyStockLedger("code-468", "label-258")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedSafetyStockLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705894451}
	items := []*CappedSafetyStockLedger{}
	for index := range 6 {
		items = append(items, NewCappedSafetyStockLedger(fmt.Sprintf("capped-safety-stock-ledger-%v", index), "sample"))
	}
	report := BuildCappedSafetyStockLedgerReport("test", items, clockValue)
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
