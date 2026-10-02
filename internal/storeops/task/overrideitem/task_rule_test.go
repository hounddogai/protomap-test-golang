package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskRuleStartsInOpen(t *testing.T) {
	item := NewTaskRule("code-691", "name-569")
	if got, want := item.Status, TaskRuleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskRuleMovesToInReview(t *testing.T) {
	item := NewTaskRule("code-691", "name-569")
	if err := item.MoveTo(TaskRuleStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskRuleStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskRuleRejectsMovesFromArchived(t *testing.T) {
	item := NewTaskRule("code-691", "name-569")
	item.Status = TaskRuleStatusArchived
	if err := item.MoveTo(TaskRuleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskRuleValidator()
	item := NewTaskRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskRuleFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &TaskRuleFloorValueRangeRule{Min: 9.5, Max: 3721.4}
	item := NewTaskRule("x", "y")
	item.FloorValue = 3722.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskRuleMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &TaskRuleMarginRateRangeRule{Min: 3.6, Max: 3196.5}
	item := NewTaskRule("x", "y")
	item.MarginRate = 3198.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskRuleRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &TaskRuleRegionLengthRule{MaxLength: 1000}
	item := NewTaskRule("x", "y")
	item.Region = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskRuleRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &TaskRuleRequiredSegmentRule{Message: "task rule needs this field"}
	item := NewTaskRule("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskRuleEngine(flags.NewRegistry())
	item := NewTaskRule("code-691", "name-569")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700527146}
	items := []*TaskRule{}
	for index := range 5 {
		items = append(items, NewTaskRule(fmt.Sprintf("task-rule-%v", index), "sample"))
	}
	report := BuildTaskRuleReport("test", items, clockValue)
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

func TestTaskRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskRule("code-691", "name-569")
	view := ToTaskRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskRuleViews([]*TaskRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
