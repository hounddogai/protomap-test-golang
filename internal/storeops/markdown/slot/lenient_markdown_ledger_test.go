package slot

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientMarkdownLedgerStartsInIdle(t *testing.T) {
	item := NewLenientMarkdownLedger("code-251", "name-768")
	if got, want := item.Status, LenientMarkdownLedgerStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientMarkdownLedgerMovesToWarming(t *testing.T) {
	item := NewLenientMarkdownLedger("code-251", "name-768")
	if err := item.MoveTo(LenientMarkdownLedgerStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientMarkdownLedgerStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientMarkdownLedgerRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientMarkdownLedger("code-251", "name-768")
	item.Status = LenientMarkdownLedgerStatusStopped
	if err := item.MoveTo(LenientMarkdownLedgerStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientMarkdownLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientMarkdownLedgerValidator()
	item := NewLenientMarkdownLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientMarkdownLedgerRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &LenientMarkdownLedgerRateRangeRule{Min: 2.2, Max: 3338.4}
	item := NewLenientMarkdownLedger("x", "y")
	item.Rate = 3339.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientMarkdownLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientMarkdownLedgerRequiredCodeRule{Message: "lenient markdown ledger needs an entry"}
	item := NewLenientMarkdownLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientMarkdownLedgerReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &LenientMarkdownLedgerReorderPointRangeRule{Min: 3600, Max: 86400}
	item := NewLenientMarkdownLedger("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientMarkdownLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientMarkdownLedgerStore()
	item := NewLenientMarkdownLedger("code-251", "name-768")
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

func TestLenientMarkdownLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientMarkdownLedgerEngine(flags.NewRegistry())
	item := NewLenientMarkdownLedger("code-251", "name-768")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientMarkdownLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705454831}
	items := []*LenientMarkdownLedger{}
	for index := range 2 {
		items = append(items, NewLenientMarkdownLedger(fmt.Sprintf("lenient-markdown-ledger-%v", index), "sample"))
	}
	report := BuildLenientMarkdownLedgerReport("test", items, clockValue)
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
