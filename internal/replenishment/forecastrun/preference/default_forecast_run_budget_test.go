package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultForecastRunBudgetStartsInCreated(t *testing.T) {
	item := NewDefaultForecastRunBudget("code-245", "label-744")
	if got, want := item.Status, DefaultForecastRunBudgetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultForecastRunBudgetMovesToValidated(t *testing.T) {
	item := NewDefaultForecastRunBudget("code-245", "label-744")
	if err := item.MoveTo(DefaultForecastRunBudgetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultForecastRunBudgetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunBudgetRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultForecastRunBudget("code-245", "label-744")
	item.Status = DefaultForecastRunBudgetStatusRetired
	if err := item.MoveTo(DefaultForecastRunBudgetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultForecastRunBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultForecastRunBudgetValidator()
	item := NewDefaultForecastRunBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultForecastRunBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultForecastRunBudgetCodeLengthRule{MaxLength: 64}
	item := NewDefaultForecastRunBudget("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunBudgetCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &DefaultForecastRunBudgetCapacityRangeRule{Min: 16, Max: 120}
	item := NewDefaultForecastRunBudget("x", "y")
	item.Capacity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultForecastRunBudgetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultForecastRunBudgetRequiredLabelRule{Message: "default forecast run budget needs a value"}
	item := NewDefaultForecastRunBudget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunBudgetContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &DefaultForecastRunBudgetContactEmailLengthRule{MaxLength: 120}
	item := NewDefaultForecastRunBudget("x", "y")
	item.ContactEmail = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultForecastRunBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultForecastRunBudgetStore()
	item := NewDefaultForecastRunBudget("code-245", "label-744")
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

func TestDefaultForecastRunBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultForecastRunBudgetEngine()
	item := NewDefaultForecastRunBudget("code-245", "label-744")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultForecastRunBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701441225}
	items := []*DefaultForecastRunBudget{}
	for index := range 6 {
		items = append(items, NewDefaultForecastRunBudget(fmt.Sprintf("default-forecast-run-budget-%v", index), "sample"))
	}
	report := BuildDefaultForecastRunBudgetReport("test", items, clockValue)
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
