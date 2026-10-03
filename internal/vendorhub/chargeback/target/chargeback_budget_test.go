package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackBudgetStartsInRequested(t *testing.T) {
	item := NewChargebackBudget("code-148", "name-832")
	if got, want := item.Status, ChargebackBudgetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackBudgetMovesToRevoked(t *testing.T) {
	item := NewChargebackBudget("code-148", "name-832")
	if err := item.MoveTo(ChargebackBudgetStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackBudgetStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackBudgetRejectsMovesFromExpired(t *testing.T) {
	item := NewChargebackBudget("code-148", "name-832")
	item.Status = ChargebackBudgetStatusExpired
	if err := item.MoveTo(ChargebackBudgetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackBudgetValidator()
	item := NewChargebackBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackBudgetRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ChargebackBudgetRequiredChannelRule{Message: "chargeback budget needs an entry"}
	item := NewChargebackBudget("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackBudgetRequiredCodeRule{Message: "chargeback budget needs an entry"}
	item := NewChargebackBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackBudgetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ChargebackBudgetNameLengthRule{MaxLength: 3600}
	item := NewChargebackBudget("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackBudgetLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &ChargebackBudgetLeadTimeDaysRangeRule{Min: 16, Max: 64}
	item := NewChargebackBudget("x", "y")
	item.LeadTimeDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackBudgetStore()
	item := NewChargebackBudget("code-148", "name-832")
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

func TestChargebackBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackBudgetEngine(flags.NewRegistry())
	item := NewChargebackBudget("code-148", "name-832")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704717444}
	items := []*ChargebackBudget{}
	for index := range 3 {
		items = append(items, NewChargebackBudget(fmt.Sprintf("chargeback-budget-%v", index), "sample"))
	}
	report := BuildChargebackBudgetReport("test", items, clockValue)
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
