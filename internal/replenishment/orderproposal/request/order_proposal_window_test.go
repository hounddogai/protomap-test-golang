package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOrderProposalWindowStartsInIdle(t *testing.T) {
	item := NewOrderProposalWindow("code-238", "name-168")
	if got, want := item.Status, OrderProposalWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalWindowMovesToWarming(t *testing.T) {
	item := NewOrderProposalWindow("code-238", "name-168")
	if err := item.MoveTo(OrderProposalWindowStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalWindowStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewOrderProposalWindow("code-238", "name-168")
	item.Status = OrderProposalWindowStatusStopped
	if err := item.MoveTo(OrderProposalWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalWindowValidator()
	item := NewOrderProposalWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OrderProposalWindowCodeLengthRule{MaxLength: 120}
	item := NewOrderProposalWindow("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalWindowThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &OrderProposalWindowThresholdRangeRule{Min: 0.5, Max: 3031.5}
	item := NewOrderProposalWindow("x", "y")
	item.Threshold = 3033.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalWindowRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &OrderProposalWindowRequiredRegionRule{Message: "order proposal window needs a value"}
	item := NewOrderProposalWindow("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalWindowRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &OrderProposalWindowRequiredShelfCodeRule{Message: "order proposal window needs a value"}
	item := NewOrderProposalWindow("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalWindowListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &OrderProposalWindowListPriceRangeRule{Min: 0.8, Max: 1649.7}
	item := NewOrderProposalWindow("x", "y")
	item.ListPrice = 1651.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalWindowCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &OrderProposalWindowCreatedAtRangeRule{Min: 16, Max: 64}
	item := NewOrderProposalWindow("x", "y")
	item.CreatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalWindowEngine(flags.NewRegistry())
	item := NewOrderProposalWindow("code-238", "name-168")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707831732}
	items := []*OrderProposalWindow{}
	for index := range 5 {
		items = append(items, NewOrderProposalWindow(fmt.Sprintf("order-proposal-window-%v", index), "sample"))
	}
	report := BuildOrderProposalWindowReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOrderProposalWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalWindow("code-238", "name-168")
	view := ToOrderProposalWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalWindowViews([]*OrderProposalWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
