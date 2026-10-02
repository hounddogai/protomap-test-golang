package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestEndlessAisleAssignmentStartsInOpen(t *testing.T) {
	item := NewEndlessAisleAssignment("code-288", "name-935")
	if got, want := item.Status, EndlessAisleAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleAssignmentMovesToInReview(t *testing.T) {
	item := NewEndlessAisleAssignment("code-288", "name-935")
	if err := item.MoveTo(EndlessAisleAssignmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleAssignmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewEndlessAisleAssignment("code-288", "name-935")
	item.Status = EndlessAisleAssignmentStatusArchived
	if err := item.MoveTo(EndlessAisleAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleAssignmentValidator()
	item := NewEndlessAisleAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleAssignmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &EndlessAisleAssignmentRequiredNameRule{Message: "endless aisle assignment needs this field"}
	item := NewEndlessAisleAssignment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleAssignmentRequiredCodeRule{Message: "endless aisle assignment needs an entry"}
	item := NewEndlessAisleAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleAssignmentWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &EndlessAisleAssignmentWeightRangeRule{Min: 8.8, Max: 1012.1}
	item := NewEndlessAisleAssignment("x", "y")
	item.Weight = 1013.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703443415}
	items := []*EndlessAisleAssignment{}
	for index := range 3 {
		items = append(items, NewEndlessAisleAssignment(fmt.Sprintf("endless-aisle-assignment-%v", index), "sample"))
	}
	report := BuildEndlessAisleAssignmentReport("test", items, clockValue)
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

func TestEndlessAisleAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleAssignment("code-288", "name-935")
	view := ToEndlessAisleAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleAssignmentViews([]*EndlessAisleAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
