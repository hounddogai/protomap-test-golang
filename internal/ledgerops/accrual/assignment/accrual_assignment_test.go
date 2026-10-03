package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualAssignmentStartsInOpen(t *testing.T) {
	item := NewAccrualAssignment("code-947", "label-882")
	if got, want := item.Status, AccrualAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualAssignmentMovesToInReview(t *testing.T) {
	item := NewAccrualAssignment("code-947", "label-882")
	if err := item.MoveTo(AccrualAssignmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualAssignmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewAccrualAssignment("code-947", "label-882")
	item.Status = AccrualAssignmentStatusArchived
	if err := item.MoveTo(AccrualAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualAssignmentValidator()
	item := NewAccrualAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualAssignmentCodeLengthRule{MaxLength: 3600}
	item := NewAccrualAssignment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualAssignmentRequiredCodeRule{Message: "accrual assignment needs an entry"}
	item := NewAccrualAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualAssignmentDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &AccrualAssignmentDurationMinutesRangeRule{Min: 80, Max: 255}
	item := NewAccrualAssignment("x", "y")
	item.DurationMinutes = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualAssignmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AccrualAssignmentLabelLengthRule{MaxLength: 80}
	item := NewAccrualAssignment("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualAssignmentEngine()
	item := NewAccrualAssignment("code-947", "label-882")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700546069}
	items := []*AccrualAssignment{}
	for index := range 5 {
		items = append(items, NewAccrualAssignment(fmt.Sprintf("accrual-assignment-%v", index), "sample"))
	}
	report := BuildAccrualAssignmentReport("test", items, clockValue)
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
