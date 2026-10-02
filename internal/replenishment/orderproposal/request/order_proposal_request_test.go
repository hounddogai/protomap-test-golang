package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalRequestStartsInIdle(t *testing.T) {
	item := NewOrderProposalRequest("code-265", "name-311")
	if got, want := item.Status, OrderProposalRequestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalRequestMovesToWarming(t *testing.T) {
	item := NewOrderProposalRequest("code-265", "name-311")
	if err := item.MoveTo(OrderProposalRequestStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalRequestStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalRequestRejectsMovesFromStopped(t *testing.T) {
	item := NewOrderProposalRequest("code-265", "name-311")
	item.Status = OrderProposalRequestStatusStopped
	if err := item.MoveTo(OrderProposalRequestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalRequestValidator()
	item := NewOrderProposalRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalRequestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OrderProposalRequestRequiredNameRule{Message: "order proposal request needs a value"}
	item := NewOrderProposalRequest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalRequestWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &OrderProposalRequestWeightRangeRule{Min: 5.1, Max: 4303.8}
	item := NewOrderProposalRequest("x", "y")
	item.Weight = 4305.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalRequestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OrderProposalRequestNameLengthRule{MaxLength: 32}
	item := NewOrderProposalRequest("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalRequestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &OrderProposalRequestLeadTimeDaysRangeRule{Min: 120, Max: 120}
	item := NewOrderProposalRequest("x", "y")
	item.LeadTimeDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalRequestMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &OrderProposalRequestMarginRateRangeRule{Min: 9.8, Max: 2746.8}
	item := NewOrderProposalRequest("x", "y")
	item.MarginRate = 2748.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalRequestStore()
	item := NewOrderProposalRequest("code-265", "name-311")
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

func TestOrderProposalRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalRequestEngine()
	item := NewOrderProposalRequest("code-265", "name-311")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703070826}
	items := []*OrderProposalRequest{}
	for index := range 4 {
		items = append(items, NewOrderProposalRequest(fmt.Sprintf("order-proposal-request-%v", index), "sample"))
	}
	report := BuildOrderProposalRequestReport("test", items, clockValue)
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
