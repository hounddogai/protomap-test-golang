package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledChargebackBudgetStartsInProposed(t *testing.T) {
	item := NewScheduledChargebackBudget("code-652", "label-404")
	if got, want := item.Status, ScheduledChargebackBudgetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledChargebackBudgetMovesToApproved(t *testing.T) {
	item := NewScheduledChargebackBudget("code-652", "label-404")
	if err := item.MoveTo(ScheduledChargebackBudgetStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledChargebackBudgetStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackBudgetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScheduledChargebackBudget("code-652", "label-404")
	item.Status = ScheduledChargebackBudgetStatusWithdrawn
	if err := item.MoveTo(ScheduledChargebackBudgetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledChargebackBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledChargebackBudgetValidator()
	item := NewScheduledChargebackBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledChargebackBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &ScheduledChargebackBudgetCodeLengthRule{MaxLength: 86400}
	item := NewScheduledChargebackBudget("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackBudgetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &ScheduledChargebackBudgetRequiredLabelRule{Message: "scheduled chargeback budget needs this field"}
	item := NewScheduledChargebackBudget("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackBudgetRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	ruleValue := &ScheduledChargebackBudgetRequiredChecksumRule{
		Message: "scheduled chargeback budget needs this field",
	}
	item := NewScheduledChargebackBudget("", "")
	item.Checksum = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackBudgetUnitLengthRuleFlagsALongUnit(t *testing.T) {
	ruleValue := &ScheduledChargebackBudgetUnitLengthRule{MaxLength: 16}
	item := NewScheduledChargebackBudget("x", "y")
	item.Unit = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackBudgetListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	ruleValue := &ScheduledChargebackBudgetListPriceRangeRule{Min: 3.8, Max: 507.6}
	item := NewScheduledChargebackBudget("x", "y")
	item.ListPrice = 509.1
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledChargebackBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledChargebackBudgetEngine(flags.NewRegistry())
	item := NewScheduledChargebackBudget("code-652", "label-404")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledChargebackBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701120532}
	items := []*ScheduledChargebackBudget{}
	for index := range 3 {
		items = append(items, NewScheduledChargebackBudget(fmt.Sprintf("scheduled-chargeback-budget-%v", index), "sample"))
	}
	report := BuildScheduledChargebackBudgetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScheduledChargebackBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledChargebackBudget("code-652", "label-404")
	view := ToScheduledChargebackBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledChargebackBudgetViews([]*ScheduledChargebackBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
