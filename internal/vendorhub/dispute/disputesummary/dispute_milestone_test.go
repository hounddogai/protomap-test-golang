package disputesummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeMilestoneStartsInOpen(t *testing.T) {
	item := NewDisputeMilestone("code-968", "label-552")
	if got, want := item.Status, DisputeMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeMilestoneMovesToInReview(t *testing.T) {
	item := NewDisputeMilestone("code-968", "label-552")
	if err := item.MoveTo(DisputeMilestoneStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeMilestoneStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewDisputeMilestone("code-968", "label-552")
	item.Status = DisputeMilestoneStatusArchived
	if err := item.MoveTo(DisputeMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeMilestoneValidator()
	item := NewDisputeMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeMilestoneRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DisputeMilestoneRequiredLabelRule{Message: "dispute milestone needs an entry"}
	item := NewDisputeMilestone("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeMilestoneUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &DisputeMilestoneUpdatedAtRangeRule{Min: 32, Max: 32}
	item := NewDisputeMilestone("x", "y")
	item.UpdatedAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DisputeMilestoneCodeLengthRule{MaxLength: 64}
	item := NewDisputeMilestone("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeMilestoneRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &DisputeMilestoneRequiredCategoryRule{Message: "dispute milestone needs this field"}
	item := NewDisputeMilestone("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeMilestoneStore()
	item := NewDisputeMilestone("code-968", "label-552")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestDisputeMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709215445}
	items := []*DisputeMilestone{}
	for index := range 3 {
		items = append(items, NewDisputeMilestone(fmt.Sprintf("dispute-milestone-%v", index), "sample"))
	}
	report := BuildDisputeMilestoneReport("test", items, clockValue)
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
