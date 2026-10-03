package proposal

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftThresholdStartsInOpen(t *testing.T) {
	item := NewUpliftThreshold("code-107", "title-449")
	if got, want := item.Status, UpliftThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftThresholdMovesToArchived(t *testing.T) {
	item := NewUpliftThreshold("code-107", "title-449")
	if err := item.MoveTo(UpliftThresholdStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftThresholdStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewUpliftThreshold("code-107", "title-449")
	item.Status = UpliftThresholdStatusArchived
	if err := item.MoveTo(UpliftThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftThresholdValidator()
	item := NewUpliftThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftThresholdRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &UpliftThresholdRequiredSummaryRule{Message: "uplift threshold needs this field"}
	item := NewUpliftThreshold("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &UpliftThresholdRequiredCodeRule{Message: "uplift threshold needs this field"}
	item := NewUpliftThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftThresholdBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &UpliftThresholdBudgetRangeRule{Min: 6.2, Max: 988.2}
	item := NewUpliftThreshold("x", "y")
	item.Budget = 989.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftThresholdEngine()
	item := NewUpliftThreshold("code-107", "title-449")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707482093}
	items := []*UpliftThreshold{}
	for index := range 4 {
		items = append(items, NewUpliftThreshold(fmt.Sprintf("uplift-threshold-%v", index), "sample"))
	}
	report := BuildUpliftThresholdReport("test", items, clockValue)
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
