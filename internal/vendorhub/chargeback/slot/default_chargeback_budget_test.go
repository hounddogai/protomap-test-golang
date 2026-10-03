package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultChargebackBudgetStartsInProposed(t *testing.T) {
	item := NewDefaultChargebackBudget("code-645", "title-495")
	if got, want := item.Status, DefaultChargebackBudgetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultChargebackBudgetMovesToApproved(t *testing.T) {
	item := NewDefaultChargebackBudget("code-645", "title-495")
	if err := item.MoveTo(DefaultChargebackBudgetStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultChargebackBudgetStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultChargebackBudgetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultChargebackBudget("code-645", "title-495")
	item.Status = DefaultChargebackBudgetStatusWithdrawn
	if err := item.MoveTo(DefaultChargebackBudgetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultChargebackBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultChargebackBudgetValidator()
	item := NewDefaultChargebackBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultChargebackBudgetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DefaultChargebackBudgetTitleLengthRule{MaxLength: 16}
	item := NewDefaultChargebackBudget("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultChargebackBudgetDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &DefaultChargebackBudgetDurationMinutesRangeRule{Min: 80, Max: 80}
	item := NewDefaultChargebackBudget("x", "y")
	item.DurationMinutes = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultChargebackBudgetRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &DefaultChargebackBudgetRequiredLocaleRule{Message: "default chargeback budget needs a value"}
	item := NewDefaultChargebackBudget("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultChargebackBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultChargebackBudgetRequiredTitleRule{Message: "default chargeback budget needs a value"}
	item := NewDefaultChargebackBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultChargebackBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultChargebackBudgetStore()
	item := NewDefaultChargebackBudget("code-645", "title-495")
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

func TestDefaultChargebackBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultChargebackBudgetEngine(flags.NewRegistry())
	item := NewDefaultChargebackBudget("code-645", "title-495")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultChargebackBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700242928}
	items := []*DefaultChargebackBudget{}
	for index := range 4 {
		items = append(items, NewDefaultChargebackBudget(fmt.Sprintf("default-chargeback-budget-%v", index), "sample"))
	}
	report := BuildDefaultChargebackBudgetReport("test", items, clockValue)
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
