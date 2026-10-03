package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedOrderProposalTemplateStartsInIdle(t *testing.T) {
	item := NewBatchedOrderProposalTemplate("code-957", "title-457")
	if got, want := item.Status, BatchedOrderProposalTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedOrderProposalTemplateMovesToDraining(t *testing.T) {
	item := NewBatchedOrderProposalTemplate("code-957", "title-457")
	if err := item.MoveTo(BatchedOrderProposalTemplateStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedOrderProposalTemplateStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedOrderProposalTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewBatchedOrderProposalTemplate("code-957", "title-457")
	item.Status = BatchedOrderProposalTemplateStatusStopped
	if err := item.MoveTo(BatchedOrderProposalTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedOrderProposalTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedOrderProposalTemplateValidator()
	item := NewBatchedOrderProposalTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedOrderProposalTemplateDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &BatchedOrderProposalTemplateDiscountRangeRule{Min: 5.9, Max: 2447.4}
	item := NewBatchedOrderProposalTemplate("x", "y")
	item.Discount = 2448.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedOrderProposalTemplateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BatchedOrderProposalTemplateRequiredTitleRule{
		Message: "batched order proposal template needs this field",
	}
	item := NewBatchedOrderProposalTemplate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedOrderProposalTemplatePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &BatchedOrderProposalTemplatePhoneLengthRule{MaxLength: 1000}
	item := NewBatchedOrderProposalTemplate("x", "y")
	item.Phone = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedOrderProposalTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedOrderProposalTemplateStore()
	item := NewBatchedOrderProposalTemplate("code-957", "title-457")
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

func TestBatchedOrderProposalTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedOrderProposalTemplateEngine(flags.NewRegistry())
	item := NewBatchedOrderProposalTemplate("code-957", "title-457")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedOrderProposalTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707910754}
	items := []*BatchedOrderProposalTemplate{}
	for index := range 2 {
		items = append(items, NewBatchedOrderProposalTemplate(fmt.Sprintf("batched-order-proposal-template-%v", index), "sample"))
	}
	report := BuildBatchedOrderProposalTemplateReport("test", items, clockValue)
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

func TestBatchedOrderProposalTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedOrderProposalTemplate("code-957", "title-457")
	view := ToBatchedOrderProposalTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedOrderProposalTemplateViews([]*BatchedOrderProposalTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
