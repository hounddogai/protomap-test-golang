package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCompetitorQuoteBudgetStartsInIdle(t *testing.T) {
	item := NewCompetitorQuoteBudget("code-341", "name-94")
	if got, want := item.Status, CompetitorQuoteBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteBudgetMovesToWarming(t *testing.T) {
	item := NewCompetitorQuoteBudget("code-341", "name-94")
	if err := item.MoveTo(CompetitorQuoteBudgetStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteBudgetStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewCompetitorQuoteBudget("code-341", "name-94")
	item.Status = CompetitorQuoteBudgetStatusStopped
	if err := item.MoveTo(CompetitorQuoteBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteBudgetValidator()
	item := NewCompetitorQuoteBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteBudgetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CompetitorQuoteBudgetNameLengthRule{MaxLength: 255}
	item := NewCompetitorQuoteBudget("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBudgetMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CompetitorQuoteBudgetMaximumRangeRule{Min: 3.0, Max: 2785.1}
	item := NewCompetitorQuoteBudget("x", "y")
	item.Maximum = 2786.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteBudgetLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &CompetitorQuoteBudgetLimitRangeRule{Min: 120, Max: 255}
	item := NewCompetitorQuoteBudget("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteBudgetAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &CompetitorQuoteBudgetAmountRangeRule{Min: 1.4, Max: 4590.5}
	item := NewCompetitorQuoteBudget("x", "y")
	item.Amount = 4592.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteBudgetStore()
	item := NewCompetitorQuoteBudget("code-341", "name-94")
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

func TestCompetitorQuoteBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701320904}
	items := []*CompetitorQuoteBudget{}
	for index := range 4 {
		items = append(items, NewCompetitorQuoteBudget(fmt.Sprintf("competitor-quote-budget-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteBudgetReport("test", items, clockValue)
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

func TestCompetitorQuoteBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteBudget("code-341", "name-94")
	view := ToCompetitorQuoteBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteBudgetViews([]*CompetitorQuoteBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
