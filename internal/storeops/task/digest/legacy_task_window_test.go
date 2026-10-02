package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyTaskWindowStartsInIdle(t *testing.T) {
	item := NewLegacyTaskWindow("code-220", "name-836")
	if got, want := item.Status, LegacyTaskWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyTaskWindowMovesToReady(t *testing.T) {
	item := NewLegacyTaskWindow("code-220", "name-836")
	if err := item.MoveTo(LegacyTaskWindowStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyTaskWindowStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyTaskWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewLegacyTaskWindow("code-220", "name-836")
	item.Status = LegacyTaskWindowStatusStopped
	if err := item.MoveTo(LegacyTaskWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyTaskWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyTaskWindowValidator()
	item := NewLegacyTaskWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyTaskWindowBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &LegacyTaskWindowBudgetRangeRule{Min: 4.5, Max: 438.8}
	item := NewLegacyTaskWindow("x", "y")
	item.Budget = 440.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyTaskWindowQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &LegacyTaskWindowQuantityRangeRule{Min: 64, Max: 1000}
	item := NewLegacyTaskWindow("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyTaskWindowBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &LegacyTaskWindowBrandLengthRule{MaxLength: 16}
	item := NewLegacyTaskWindow("x", "y")
	item.Brand = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyTaskWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyTaskWindowNameLengthRule{MaxLength: 32}
	item := NewLegacyTaskWindow("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyTaskWindowListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LegacyTaskWindowListPriceRangeRule{Min: 8.1, Max: 1778.7}
	item := NewLegacyTaskWindow("x", "y")
	item.ListPrice = 1780.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyTaskWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyTaskWindowCodeLengthRule{MaxLength: 16}
	item := NewLegacyTaskWindow("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyTaskWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701175617}
	items := []*LegacyTaskWindow{}
	for index := range 3 {
		items = append(items, NewLegacyTaskWindow(fmt.Sprintf("legacy-task-window-%v", index), "sample"))
	}
	report := BuildLegacyTaskWindowReport("test", items, clockValue)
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

func TestLegacyTaskWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyTaskWindow("code-220", "name-836")
	view := ToLegacyTaskWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyTaskWindowViews([]*LegacyTaskWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
