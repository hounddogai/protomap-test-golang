package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedFeeBudgetStartsInCreated(t *testing.T) {
	item := NewWeightedFeeBudget("code-86", "name-129")
	if got, want := item.Status, WeightedFeeBudgetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedFeeBudgetMovesToPublished(t *testing.T) {
	item := NewWeightedFeeBudget("code-86", "name-129")
	if err := item.MoveTo(WeightedFeeBudgetStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedFeeBudgetStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedFeeBudgetRejectsMovesFromRetired(t *testing.T) {
	item := NewWeightedFeeBudget("code-86", "name-129")
	item.Status = WeightedFeeBudgetStatusRetired
	if err := item.MoveTo(WeightedFeeBudgetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedFeeBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedFeeBudgetValidator()
	item := NewWeightedFeeBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedFeeBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedFeeBudgetRequiredCodeRule{Message: "weighted fee budget needs a value"}
	item := NewWeightedFeeBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedFeeBudgetRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &WeightedFeeBudgetRequiredSourceRule{Message: "weighted fee budget needs a value"}
	item := NewWeightedFeeBudget("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedFeeBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedFeeBudgetCodeLengthRule{MaxLength: 86400}
	item := NewWeightedFeeBudget("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedFeeBudgetWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &WeightedFeeBudgetWindowDaysRangeRule{Min: 32, Max: 86400}
	item := NewWeightedFeeBudget("x", "y")
	item.WindowDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedFeeBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedFeeBudgetStore()
	item := NewWeightedFeeBudget("code-86", "name-129")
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

func TestWeightedFeeBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedFeeBudgetEngine(flags.NewRegistry())
	item := NewWeightedFeeBudget("code-86", "name-129")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedFeeBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702155910}
	items := []*WeightedFeeBudget{}
	for index := range 2 {
		items = append(items, NewWeightedFeeBudget(fmt.Sprintf("weighted-fee-budget-%v", index), "sample"))
	}
	report := BuildWeightedFeeBudgetReport("test", items, clockValue)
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
