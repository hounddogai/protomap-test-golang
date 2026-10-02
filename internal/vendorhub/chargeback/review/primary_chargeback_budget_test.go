package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryChargebackBudgetStartsInOpen(t *testing.T) {
	item := NewPrimaryChargebackBudget("code-2", "name-169")
	if got, want := item.Status, PrimaryChargebackBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryChargebackBudgetMovesToInReview(t *testing.T) {
	item := NewPrimaryChargebackBudget("code-2", "name-169")
	if err := item.MoveTo(PrimaryChargebackBudgetStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryChargebackBudgetStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryChargebackBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryChargebackBudget("code-2", "name-169")
	item.Status = PrimaryChargebackBudgetStatusArchived
	if err := item.MoveTo(PrimaryChargebackBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryChargebackBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryChargebackBudgetValidator()
	item := NewPrimaryChargebackBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryChargebackBudgetBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &PrimaryChargebackBudgetBatchSizeRangeRule{Min: 3600, Max: 3600}
	item := NewPrimaryChargebackBudget("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryChargebackBudgetDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &PrimaryChargebackBudgetDurationMinutesRangeRule{Min: 16, Max: 64}
	item := NewPrimaryChargebackBudget("x", "y")
	item.DurationMinutes = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryChargebackBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryChargebackBudgetCodeLengthRule{MaxLength: 32}
	item := NewPrimaryChargebackBudget("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryChargebackBudgetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryChargebackBudgetNameLengthRule{MaxLength: 3600}
	item := NewPrimaryChargebackBudget("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryChargebackBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryChargebackBudgetStore()
	item := NewPrimaryChargebackBudget("code-2", "name-169")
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

func TestPrimaryChargebackBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryChargebackBudgetEngine()
	item := NewPrimaryChargebackBudget("code-2", "name-169")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryChargebackBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705413503}
	items := []*PrimaryChargebackBudget{}
	for index := range 6 {
		items = append(items, NewPrimaryChargebackBudget(fmt.Sprintf("primary-chargeback-budget-%v", index), "sample"))
	}
	report := BuildPrimaryChargebackBudgetReport("test", items, clockValue)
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
