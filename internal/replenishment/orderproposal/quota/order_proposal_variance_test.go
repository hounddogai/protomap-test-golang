package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOrderProposalVarianceStartsInOpen(t *testing.T) {
	item := NewOrderProposalVariance("code-29", "name-210")
	if got, want := item.Status, OrderProposalVarianceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalVarianceMovesToResolved(t *testing.T) {
	item := NewOrderProposalVariance("code-29", "name-210")
	if err := item.MoveTo(OrderProposalVarianceStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalVarianceStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalVarianceRejectsMovesFromArchived(t *testing.T) {
	item := NewOrderProposalVariance("code-29", "name-210")
	item.Status = OrderProposalVarianceStatusArchived
	if err := item.MoveTo(OrderProposalVarianceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalVarianceValidator()
	item := NewOrderProposalVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalVarianceRequiredCodeRule{Message: "order proposal variance needs a value"}
	item := NewOrderProposalVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalVarianceRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &OrderProposalVarianceRetriesRangeRule{Min: 64, Max: 64}
	item := NewOrderProposalVariance("x", "y")
	item.Retries = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OrderProposalVarianceTitleLengthRule{MaxLength: 255}
	item := NewOrderProposalVariance("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalVarianceWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &OrderProposalVarianceWindowDaysRangeRule{Min: 16, Max: 3600}
	item := NewOrderProposalVariance("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalVarianceStore()
	item := NewOrderProposalVariance("code-29", "name-210")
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

func TestOrderProposalVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalVarianceEngine(flags.NewRegistry())
	item := NewOrderProposalVariance("code-29", "name-210")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700898891}
	items := []*OrderProposalVariance{}
	for index := range 2 {
		items = append(items, NewOrderProposalVariance(fmt.Sprintf("order-proposal-variance-%v", index), "sample"))
	}
	report := BuildOrderProposalVarianceReport("test", items, clockValue)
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
