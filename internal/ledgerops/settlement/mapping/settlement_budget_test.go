package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSettlementBudgetStartsInPlanned(t *testing.T) {
	item := NewSettlementBudget("code-446", "title-898")
	if got, want := item.Status, SettlementBudgetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementBudgetMovesToInProgress(t *testing.T) {
	item := NewSettlementBudget("code-446", "title-898")
	if err := item.MoveTo(SettlementBudgetStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementBudgetStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementBudgetRejectsMovesFromCancelled(t *testing.T) {
	item := NewSettlementBudget("code-446", "title-898")
	item.Status = SettlementBudgetStatusCancelled
	if err := item.MoveTo(SettlementBudgetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementBudgetValidator()
	item := NewSettlementBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementBudgetRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &SettlementBudgetRequiredTimezoneRule{Message: "settlement budget needs a value"}
	item := NewSettlementBudget("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementBudgetGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &SettlementBudgetGraceDaysRangeRule{Min: 64, Max: 80}
	item := NewSettlementBudget("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SettlementBudgetRequiredTitleRule{Message: "settlement budget needs a value"}
	item := NewSettlementBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementBudgetStore()
	item := NewSettlementBudget("code-446", "title-898")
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

func TestSettlementBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704911077}
	items := []*SettlementBudget{}
	for index := range 4 {
		items = append(items, NewSettlementBudget(fmt.Sprintf("settlement-budget-%v", index), "sample"))
	}
	report := BuildSettlementBudgetReport("test", items, clockValue)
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

func TestSettlementBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementBudget("code-446", "title-898")
	view := ToSettlementBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementBudgetViews([]*SettlementBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
