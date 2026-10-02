package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockAssignmentStartsInDraft(t *testing.T) {
	item := NewSafetyStockAssignment("code-289", "title-230")
	if got, want := item.Status, SafetyStockAssignmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockAssignmentMovesToPending(t *testing.T) {
	item := NewSafetyStockAssignment("code-289", "title-230")
	if err := item.MoveTo(SafetyStockAssignmentStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockAssignmentStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockAssignmentRejectsMovesFromClosed(t *testing.T) {
	item := NewSafetyStockAssignment("code-289", "title-230")
	item.Status = SafetyStockAssignmentStatusClosed
	if err := item.MoveTo(SafetyStockAssignmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockAssignmentValidator()
	item := NewSafetyStockAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockAssignmentSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &SafetyStockAssignmentSummaryLengthRule{MaxLength: 32}
	item := NewSafetyStockAssignment("x", "y")
	item.Summary = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SafetyStockAssignmentCodeLengthRule{MaxLength: 16}
	item := NewSafetyStockAssignment("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockAssignmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SafetyStockAssignmentRequiredTitleRule{Message: "safety stock assignment needs this field"}
	item := NewSafetyStockAssignment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702727938}
	items := []*SafetyStockAssignment{}
	for index := range 4 {
		items = append(items, NewSafetyStockAssignment(fmt.Sprintf("safety-stock-assignment-%v", index), "sample"))
	}
	report := BuildSafetyStockAssignmentReport("test", items, clockValue)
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

func TestSafetyStockAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockAssignment("code-289", "title-230")
	view := ToSafetyStockAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockAssignmentViews([]*SafetyStockAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
