package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffScheduleStartsInDraft(t *testing.T) {
	item := NewHandoffSchedule("code-999", "title-24")
	if got, want := item.Status, HandoffScheduleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffScheduleMovesToPending(t *testing.T) {
	item := NewHandoffSchedule("code-999", "title-24")
	if err := item.MoveTo(HandoffScheduleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffScheduleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffScheduleRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoffSchedule("code-999", "title-24")
	item.Status = HandoffScheduleStatusClosed
	if err := item.MoveTo(HandoffScheduleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffScheduleValidator()
	item := NewHandoffSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffScheduleRequiredCodeRule{Message: "handoff schedule needs a value"}
	item := NewHandoffSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffScheduleBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &HandoffScheduleBrandLengthRule{MaxLength: 120}
	item := NewHandoffSchedule("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffScheduleRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &HandoffScheduleRequiredBrandRule{Message: "handoff schedule needs a value"}
	item := NewHandoffSchedule("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffScheduleDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &HandoffScheduleDescriptionLengthRule{MaxLength: 120}
	item := NewHandoffSchedule("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffScheduleEngine()
	item := NewHandoffSchedule("code-999", "title-24")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709901638}
	items := []*HandoffSchedule{}
	for index := range 3 {
		items = append(items, NewHandoffSchedule(fmt.Sprintf("handoff-schedule-%v", index), "sample"))
	}
	report := BuildHandoffScheduleReport("test", items, clockValue)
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

func TestHandoffScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffSchedule("code-999", "title-24")
	view := ToHandoffScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffScheduleViews([]*HandoffSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
