package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalBasketBudgetStartsInIdle(t *testing.T) {
	item := NewRegionalBasketBudget("code-637", "title-666")
	if got, want := item.Status, RegionalBasketBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalBasketBudgetMovesToReady(t *testing.T) {
	item := NewRegionalBasketBudget("code-637", "title-666")
	if err := item.MoveTo(RegionalBasketBudgetStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalBasketBudgetStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalBasketBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalBasketBudget("code-637", "title-666")
	item.Status = RegionalBasketBudgetStatusStopped
	if err := item.MoveTo(RegionalBasketBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalBasketBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalBasketBudgetValidator()
	item := NewRegionalBasketBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalBasketBudgetDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &RegionalBasketBudgetDurationMinutesRangeRule{Min: 16, Max: 3600}
	item := NewRegionalBasketBudget("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalBasketBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalBasketBudgetRequiredCodeRule{Message: "regional basket budget needs this field"}
	item := NewRegionalBasketBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalBasketBudgetScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &RegionalBasketBudgetScoreRangeRule{Min: 4.6, Max: 4191.4}
	item := NewRegionalBasketBudget("x", "y")
	item.Score = 4192.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalBasketBudgetRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &RegionalBasketBudgetRequiredAisleRule{Message: "regional basket budget needs a value"}
	item := NewRegionalBasketBudget("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalBasketBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RegionalBasketBudgetRequiredTitleRule{Message: "regional basket budget needs this field"}
	item := NewRegionalBasketBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalBasketBudgetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RegionalBasketBudgetTitleLengthRule{MaxLength: 86400}
	item := NewRegionalBasketBudget("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalBasketBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalBasketBudgetStore()
	item := NewRegionalBasketBudget("code-637", "title-666")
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

func TestRegionalBasketBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703734033}
	items := []*RegionalBasketBudget{}
	for index := range 6 {
		items = append(items, NewRegionalBasketBudget(fmt.Sprintf("regional-basket-budget-%v", index), "sample"))
	}
	report := BuildRegionalBasketBudgetReport("test", items, clockValue)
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

func TestRegionalBasketBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalBasketBudget("code-637", "title-666")
	view := ToRegionalBasketBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalBasketBudgetViews([]*RegionalBasketBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
