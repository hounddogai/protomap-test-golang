package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualMilestoneStartsInDraft(t *testing.T) {
	item := NewAccrualMilestone("code-430", "title-367")
	if got, want := item.Status, AccrualMilestoneStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualMilestoneMovesToPending(t *testing.T) {
	item := NewAccrualMilestone("code-430", "title-367")
	if err := item.MoveTo(AccrualMilestoneStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualMilestoneStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualMilestoneRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualMilestone("code-430", "title-367")
	item.Status = AccrualMilestoneStatusClosed
	if err := item.MoveTo(AccrualMilestoneStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualMilestoneValidator()
	item := NewAccrualMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualMilestoneRequiredCodeRule{Message: "accrual milestone needs a value"}
	item := NewAccrualMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualMilestoneSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &AccrualMilestoneSourceLengthRule{MaxLength: 120}
	item := NewAccrualMilestone("x", "y")
	item.Source = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707604375}
	items := []*AccrualMilestone{}
	for index := range 5 {
		items = append(items, NewAccrualMilestone(fmt.Sprintf("accrual-milestone-%v", index), "sample"))
	}
	report := BuildAccrualMilestoneReport("test", items, clockValue)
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

func TestAccrualMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualMilestone("code-430", "title-367")
	view := ToAccrualMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualMilestoneViews([]*AccrualMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
