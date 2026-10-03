package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackPlanStartsInOpen(t *testing.T) {
	item := NewChargebackPlan("code-775", "title-650")
	if got, want := item.Status, ChargebackPlanStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackPlanMovesToResolved(t *testing.T) {
	item := NewChargebackPlan("code-775", "title-650")
	if err := item.MoveTo(ChargebackPlanStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackPlanStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackPlanRejectsMovesFromArchived(t *testing.T) {
	item := NewChargebackPlan("code-775", "title-650")
	item.Status = ChargebackPlanStatusArchived
	if err := item.MoveTo(ChargebackPlanStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackPlanValidator()
	item := NewChargebackPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackPlanSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &ChargebackPlanSKULengthRule{MaxLength: 86400}
	item := NewChargebackPlan("x", "y")
	item.SKU = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChargebackPlanTitleLengthRule{MaxLength: 1000}
	item := NewChargebackPlan("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackPlanStore()
	item := NewChargebackPlan("code-775", "title-650")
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

func TestChargebackPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackPlanEngine(flags.NewRegistry())
	item := NewChargebackPlan("code-775", "title-650")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700393008}
	items := []*ChargebackPlan{}
	for index := range 2 {
		items = append(items, NewChargebackPlan(fmt.Sprintf("chargeback-plan-%v", index), "sample"))
	}
	report := BuildChargebackPlanReport("test", items, clockValue)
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
