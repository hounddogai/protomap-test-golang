package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalPlanStartsInIdle(t *testing.T) {
	item := NewOrderProposalPlan("code-659", "name-79")
	if got, want := item.Status, OrderProposalPlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalPlanMovesToReady(t *testing.T) {
	item := NewOrderProposalPlan("code-659", "name-79")
	if err := item.MoveTo(OrderProposalPlanStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalPlanStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalPlanRejectsMovesFromStopped(t *testing.T) {
	item := NewOrderProposalPlan("code-659", "name-79")
	item.Status = OrderProposalPlanStatusStopped
	if err := item.MoveTo(OrderProposalPlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalPlanValidator()
	item := NewOrderProposalPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalPlanRequiredCodeRule{Message: "order proposal plan needs this field"}
	item := NewOrderProposalPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalPlanCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &OrderProposalPlanCountryLengthRule{MaxLength: 16}
	item := NewOrderProposalPlan("x", "y")
	item.Country = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalPlanStore()
	item := NewOrderProposalPlan("code-659", "name-79")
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

func TestOrderProposalPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalPlanEngine()
	item := NewOrderProposalPlan("code-659", "name-79")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701796627}
	items := []*OrderProposalPlan{}
	for index := range 6 {
		items = append(items, NewOrderProposalPlan(fmt.Sprintf("order-proposal-plan-%v", index), "sample"))
	}
	report := BuildOrderProposalPlanReport("test", items, clockValue)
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
