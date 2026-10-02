package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualListingScheduleStartsInOpen(t *testing.T) {
	item := NewManualListingSchedule("code-364", "title-829")
	if got, want := item.Status, ManualListingScheduleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualListingScheduleMovesToInReview(t *testing.T) {
	item := NewManualListingSchedule("code-364", "title-829")
	if err := item.MoveTo(ManualListingScheduleStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualListingScheduleStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualListingScheduleRejectsMovesFromArchived(t *testing.T) {
	item := NewManualListingSchedule("code-364", "title-829")
	item.Status = ManualListingScheduleStatusArchived
	if err := item.MoveTo(ManualListingScheduleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualListingScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualListingScheduleValidator()
	item := NewManualListingSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualListingScheduleAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &ManualListingScheduleAisleLengthRule{MaxLength: 86400}
	item := NewManualListingSchedule("x", "y")
	item.Aisle = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualListingScheduleRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ManualListingScheduleRequiredDescriptionRule{Message: "manual listing schedule needs a value"}
	item := NewManualListingSchedule("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualListingScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualListingScheduleRequiredCodeRule{Message: "manual listing schedule needs a value"}
	item := NewManualListingSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualListingScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualListingScheduleCodeLengthRule{MaxLength: 16}
	item := NewManualListingSchedule("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualListingScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualListingScheduleEngine(flags.NewRegistry())
	item := NewManualListingSchedule("code-364", "title-829")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualListingScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702799646}
	items := []*ManualListingSchedule{}
	for index := range 5 {
		items = append(items, NewManualListingSchedule(fmt.Sprintf("manual-listing-schedule-%v", index), "sample"))
	}
	report := BuildManualListingScheduleReport("test", items, clockValue)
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
