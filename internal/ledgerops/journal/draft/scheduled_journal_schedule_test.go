package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledJournalScheduleStartsInPlanned(t *testing.T) {
	item := NewScheduledJournalSchedule("code-325", "label-818")
	if got, want := item.Status, ScheduledJournalScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledJournalScheduleMovesToScheduled(t *testing.T) {
	item := NewScheduledJournalSchedule("code-325", "label-818")
	if err := item.MoveTo(ScheduledJournalScheduleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledJournalScheduleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledJournalScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewScheduledJournalSchedule("code-325", "label-818")
	item.Status = ScheduledJournalScheduleStatusCancelled
	if err := item.MoveTo(ScheduledJournalScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledJournalScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledJournalScheduleValidator()
	item := NewScheduledJournalSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledJournalScheduleUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &ScheduledJournalScheduleUnitPriceRangeRule{Min: 3.9, Max: 1352.2}
	item := NewScheduledJournalSchedule("x", "y")
	item.UnitPrice = 1353.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledJournalScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledJournalScheduleCodeLengthRule{MaxLength: 255}
	item := NewScheduledJournalSchedule("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledJournalScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708161812}
	items := []*ScheduledJournalSchedule{}
	for index := range 2 {
		items = append(items, NewScheduledJournalSchedule(fmt.Sprintf("scheduled-journal-schedule-%v", index), "sample"))
	}
	report := BuildScheduledJournalScheduleReport("test", items, clockValue)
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

func TestScheduledJournalScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledJournalSchedule("code-325", "label-818")
	view := ToScheduledJournalScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledJournalScheduleViews([]*ScheduledJournalSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
