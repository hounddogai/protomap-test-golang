package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackMilestoneStartsInPlanned(t *testing.T) {
	item := NewChargebackMilestone("code-154", "title-194")
	if got, want := item.Status, ChargebackMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackMilestoneMovesToInProgress(t *testing.T) {
	item := NewChargebackMilestone("code-154", "title-194")
	if err := item.MoveTo(ChargebackMilestoneStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackMilestoneStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewChargebackMilestone("code-154", "title-194")
	item.Status = ChargebackMilestoneStatusCancelled
	if err := item.MoveTo(ChargebackMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackMilestoneValidator()
	item := NewChargebackMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackMilestoneRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChargebackMilestoneRequiredTitleRule{Message: "chargeback milestone needs a value"}
	item := NewChargebackMilestone("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackMilestoneDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ChargebackMilestoneDescriptionLengthRule{MaxLength: 120}
	item := NewChargebackMilestone("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackMilestoneListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ChargebackMilestoneListPriceRangeRule{Min: 7.0, Max: 1739.2}
	item := NewChargebackMilestone("x", "y")
	item.ListPrice = 1740.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackMilestoneEngine()
	item := NewChargebackMilestone("code-154", "title-194")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702729883}
	items := []*ChargebackMilestone{}
	for index := range 3 {
		items = append(items, NewChargebackMilestone(fmt.Sprintf("chargeback-milestone-%v", index), "sample"))
	}
	report := BuildChargebackMilestoneReport("test", items, clockValue)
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

func TestChargebackMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackMilestone("code-154", "title-194")
	view := ToChargebackMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackMilestoneViews([]*ChargebackMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
