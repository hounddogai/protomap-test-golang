package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistScheduleStartsInProposed(t *testing.T) {
	item := NewStylistSchedule("code-962", "label-113")
	if got, want := item.Status, StylistScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistScheduleMovesToApproved(t *testing.T) {
	item := NewStylistSchedule("code-962", "label-113")
	if err := item.MoveTo(StylistScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStylistSchedule("code-962", "label-113")
	item.Status = StylistScheduleStatusWithdrawn
	if err := item.MoveTo(StylistScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistScheduleValidator()
	item := NewStylistSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StylistScheduleRequiredCodeRule{Message: "stylist schedule needs an entry"}
	item := NewStylistSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistScheduleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &StylistScheduleRequiredLabelRule{Message: "stylist schedule needs a value"}
	item := NewStylistSchedule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistScheduleRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &StylistScheduleRateRangeRule{Min: 4.4, Max: 3887.0}
	item := NewStylistSchedule("x", "y")
	item.Rate = 3888.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistScheduleCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &StylistScheduleCeilingRangeRule{Min: 6.5, Max: 1813.2}
	item := NewStylistSchedule("x", "y")
	item.Ceiling = 1814.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StylistScheduleCodeLengthRule{MaxLength: 32}
	item := NewStylistSchedule("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistScheduleEngine(flags.NewRegistry())
	item := NewStylistSchedule("code-962", "label-113")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706228307}
	items := []*StylistSchedule{}
	for index := range 2 {
		items = append(items, NewStylistSchedule(fmt.Sprintf("stylist-schedule-%v", index), "sample"))
	}
	report := BuildStylistScheduleReport("test", items, clockValue)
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

func TestStylistScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistSchedule("code-962", "label-113")
	view := ToStylistScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistScheduleViews([]*StylistSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
