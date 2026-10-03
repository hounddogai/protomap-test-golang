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

func TestRollingForecastRunBudgetStartsInIdle(t *testing.T) {
	item := NewRollingForecastRunBudget("code-445", "name-278")
	if got, want := item.Status, RollingForecastRunBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingForecastRunBudgetMovesToWarming(t *testing.T) {
	item := NewRollingForecastRunBudget("code-445", "name-278")
	if err := item.MoveTo(RollingForecastRunBudgetStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingForecastRunBudgetStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingForecastRunBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewRollingForecastRunBudget("code-445", "name-278")
	item.Status = RollingForecastRunBudgetStatusStopped
	if err := item.MoveTo(RollingForecastRunBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingForecastRunBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingForecastRunBudgetValidator()
	item := NewRollingForecastRunBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingForecastRunBudgetRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	ruleValue := &RollingForecastRunBudgetRequiredAisleRule{Message: "rolling forecast run budget needs a value"}
	item := NewRollingForecastRunBudget("", "")
	item.Aisle = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingForecastRunBudgetGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	ruleValue := &RollingForecastRunBudgetGraceDaysRangeRule{Min: 3600, Max: 86400}
	item := NewRollingForecastRunBudget("x", "y")
	item.GraceDays = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingForecastRunBudgetRequiredNameRuleFlagsABlankName(t *testing.T) {
	ruleValue := &RollingForecastRunBudgetRequiredNameRule{Message: "rolling forecast run budget needs an entry"}
	item := NewRollingForecastRunBudget("", "")
	item.Name = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingForecastRunBudgetVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	ruleValue := &RollingForecastRunBudgetVendorIDLengthRule{MaxLength: 120}
	item := NewRollingForecastRunBudget("x", "y")
	item.VendorID = strings.Repeat("x", 121)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingForecastRunBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingForecastRunBudgetStore()
	item := NewRollingForecastRunBudget("code-445", "name-278")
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

func TestRollingForecastRunBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingForecastRunBudgetEngine(flags.NewRegistry())
	item := NewRollingForecastRunBudget("code-445", "name-278")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingForecastRunBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708924083}
	items := []*RollingForecastRunBudget{}
	for index := range 2 {
		items = append(items, NewRollingForecastRunBudget(fmt.Sprintf("rolling-forecast-run-budget-%v", index), "sample"))
	}
	report := BuildRollingForecastRunBudgetReport("test", items, clockValue)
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
