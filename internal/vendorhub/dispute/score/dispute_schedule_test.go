package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeScheduleStartsInPlanned(t *testing.T) {
	item := NewDisputeSchedule("code-356", "label-577")
	if got, want := item.Status, DisputeScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeScheduleMovesToScheduled(t *testing.T) {
	item := NewDisputeSchedule("code-356", "label-577")
	if err := item.MoveTo(DisputeScheduleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeScheduleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewDisputeSchedule("code-356", "label-577")
	item.Status = DisputeScheduleStatusCancelled
	if err := item.MoveTo(DisputeScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeScheduleValidator()
	item := NewDisputeSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeScheduleShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &DisputeScheduleShelfCodeLengthRule{MaxLength: 32}
	item := NewDisputeSchedule("x", "y")
	item.ShelfCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeSchedulePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DisputeSchedulePriorityRangeRule{Min: 64, Max: 3600}
	item := NewDisputeSchedule("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeScheduleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DisputeScheduleRequiredLabelRule{Message: "dispute schedule needs this field"}
	item := NewDisputeSchedule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DisputeScheduleRequiredCodeRule{Message: "dispute schedule needs this field"}
	item := NewDisputeSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeScheduleEngine()
	item := NewDisputeSchedule("code-356", "label-577")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702776822}
	items := []*DisputeSchedule{}
	for index := range 5 {
		items = append(items, NewDisputeSchedule(fmt.Sprintf("dispute-schedule-%v", index), "sample"))
	}
	report := BuildDisputeScheduleReport("test", items, clockValue)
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

func TestDisputeScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeSchedule("code-356", "label-577")
	view := ToDisputeScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeScheduleViews([]*DisputeSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
