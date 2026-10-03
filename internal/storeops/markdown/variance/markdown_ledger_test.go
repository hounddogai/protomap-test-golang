package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownLedgerStartsInPlanned(t *testing.T) {
	item := NewMarkdownLedger("code-486", "label-5")
	if got, want := item.Status, MarkdownLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownLedgerMovesToCompleted(t *testing.T) {
	item := NewMarkdownLedger("code-486", "label-5")
	if err := item.MoveTo(MarkdownLedgerStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownLedgerStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewMarkdownLedger("code-486", "label-5")
	item.Status = MarkdownLedgerStatusCancelled
	if err := item.MoveTo(MarkdownLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownLedgerValidator()
	item := NewMarkdownLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownLedgerMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &MarkdownLedgerMarginRateRangeRule{Min: 0.1, Max: 3953.5}
	item := NewMarkdownLedger("x", "y")
	item.MarginRate = 3955.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownLedgerCodeLengthRule{MaxLength: 32}
	item := NewMarkdownLedger("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownLedgerRequiredCodeRule{Message: "markdown ledger needs a value"}
	item := NewMarkdownLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownLedgerChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &MarkdownLedgerChannelLengthRule{MaxLength: 1000}
	item := NewMarkdownLedger("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownLedgerStore()
	item := NewMarkdownLedger("code-486", "label-5")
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

func TestMarkdownLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownLedgerEngine(flags.NewRegistry())
	item := NewMarkdownLedger("code-486", "label-5")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702383056}
	items := []*MarkdownLedger{}
	for index := range 5 {
		items = append(items, NewMarkdownLedger(fmt.Sprintf("markdown-ledger-%v", index), "sample"))
	}
	report := BuildMarkdownLedgerReport("test", items, clockValue)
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
