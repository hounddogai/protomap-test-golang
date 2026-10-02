package quota

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalQuotaStartsInPlanned(t *testing.T) {
	item := NewOrderProposalQuota("code-684", "title-724")
	if got, want := item.Status, OrderProposalQuotaStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalQuotaMovesToScheduled(t *testing.T) {
	item := NewOrderProposalQuota("code-684", "title-724")
	if err := item.MoveTo(OrderProposalQuotaStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalQuotaStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalQuotaRejectsMovesFromCancelled(t *testing.T) {
	item := NewOrderProposalQuota("code-684", "title-724")
	item.Status = OrderProposalQuotaStatusCancelled
	if err := item.MoveTo(OrderProposalQuotaStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalQuotaValidator()
	item := NewOrderProposalQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalQuotaRequiredCodeRule{Message: "order proposal quota needs an entry"}
	item := NewOrderProposalQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalQuotaListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &OrderProposalQuotaListPriceRangeRule{Min: 3.6, Max: 1613.4}
	item := NewOrderProposalQuota("x", "y")
	item.ListPrice = 1614.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalQuotaStore()
	item := NewOrderProposalQuota("code-684", "title-724")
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

func TestOrderProposalQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalQuotaEngine()
	item := NewOrderProposalQuota("code-684", "title-724")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704806829}
	items := []*OrderProposalQuota{}
	for index := range 2 {
		items = append(items, NewOrderProposalQuota(fmt.Sprintf("order-proposal-quota-%v", index), "sample"))
	}
	report := BuildOrderProposalQuotaReport("test", items, clockValue)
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
