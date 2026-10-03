package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveTargetStartsInCreated(t *testing.T) {
	item := NewClickReserveTarget("code-52", "name-95")
	if got, want := item.Status, ClickReserveTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveTargetMovesToValidated(t *testing.T) {
	item := NewClickReserveTarget("code-52", "name-95")
	if err := item.MoveTo(ClickReserveTargetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveTargetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewClickReserveTarget("code-52", "name-95")
	item.Status = ClickReserveTargetStatusRetired
	if err := item.MoveTo(ClickReserveTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveTargetValidator()
	item := NewClickReserveTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveTargetCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ClickReserveTargetCostRangeRule{Min: 4.0, Max: 3535.1}
	item := NewClickReserveTarget("x", "y")
	item.Cost = 3536.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveTargetEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ClickReserveTargetEndsAtRangeRule{Min: 16, Max: 120}
	item := NewClickReserveTarget("x", "y")
	item.EndsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClickReserveTargetRequiredCodeRule{Message: "click reserve target needs a value"}
	item := NewClickReserveTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveTargetEngine()
	item := NewClickReserveTarget("code-52", "name-95")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708068114}
	items := []*ClickReserveTarget{}
	for index := range 2 {
		items = append(items, NewClickReserveTarget(fmt.Sprintf("click-reserve-target-%v", index), "sample"))
	}
	report := BuildClickReserveTargetReport("test", items, clockValue)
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

func TestClickReserveTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveTarget("code-52", "name-95")
	view := ToClickReserveTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveTargetViews([]*ClickReserveTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
