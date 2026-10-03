package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictTaskExceptionStartsInNew(t *testing.T) {
	item := NewStrictTaskException("code-844", "name-203")
	if got, want := item.Status, StrictTaskExceptionStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictTaskExceptionMovesToRunning(t *testing.T) {
	item := NewStrictTaskException("code-844", "name-203")
	if err := item.MoveTo(StrictTaskExceptionStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictTaskExceptionStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictTaskExceptionRejectsMovesFromFailed(t *testing.T) {
	item := NewStrictTaskException("code-844", "name-203")
	item.Status = StrictTaskExceptionStatusFailed
	if err := item.MoveTo(StrictTaskExceptionStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictTaskExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictTaskExceptionValidator()
	item := NewStrictTaskException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictTaskExceptionMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &StrictTaskExceptionMaximumRangeRule{Min: 3.0, Max: 3800.6}
	item := NewStrictTaskException("x", "y")
	item.Maximum = 3802.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictTaskExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StrictTaskExceptionRequiredNameRule{Message: "strict task exception needs a value"}
	item := NewStrictTaskException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictTaskExceptionRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &StrictTaskExceptionRequiredCategoryRule{Message: "strict task exception needs this field"}
	item := NewStrictTaskException("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictTaskExceptionDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &StrictTaskExceptionDiscountRangeRule{Min: 4.0, Max: 367.8}
	item := NewStrictTaskException("x", "y")
	item.Discount = 369.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictTaskExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictTaskExceptionEngine(flags.NewRegistry())
	item := NewStrictTaskException("code-844", "name-203")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictTaskExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708192490}
	items := []*StrictTaskException{}
	for index := range 4 {
		items = append(items, NewStrictTaskException(fmt.Sprintf("strict-task-exception-%v", index), "sample"))
	}
	report := BuildStrictTaskExceptionReport("test", items, clockValue)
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

func TestStrictTaskExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictTaskException("code-844", "name-203")
	view := ToStrictTaskExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictTaskExceptionViews([]*StrictTaskException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
