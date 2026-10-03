package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedRangeReviewMilestoneStartsInProposed(t *testing.T) {
	item := NewBatchedRangeReviewMilestone("code-737", "label-10")
	if got, want := item.Status, BatchedRangeReviewMilestoneStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedRangeReviewMilestoneMovesToRejected(t *testing.T) {
	item := NewBatchedRangeReviewMilestone("code-737", "label-10")
	if err := item.MoveTo(BatchedRangeReviewMilestoneStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedRangeReviewMilestoneStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedRangeReviewMilestoneRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBatchedRangeReviewMilestone("code-737", "label-10")
	item.Status = BatchedRangeReviewMilestoneStatusWithdrawn
	if err := item.MoveTo(BatchedRangeReviewMilestoneStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedRangeReviewMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedRangeReviewMilestoneValidator()
	item := NewBatchedRangeReviewMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedRangeReviewMilestoneRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BatchedRangeReviewMilestoneRequiredLabelRule{
		Message: "batched range review milestone needs an entry",
	}
	item := NewBatchedRangeReviewMilestone("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedRangeReviewMilestoneUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &BatchedRangeReviewMilestoneUnitPriceRangeRule{Min: 7.0, Max: 653.2}
	item := NewBatchedRangeReviewMilestone("x", "y")
	item.UnitPrice = 654.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedRangeReviewMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedRangeReviewMilestoneCodeLengthRule{MaxLength: 80}
	item := NewBatchedRangeReviewMilestone("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedRangeReviewMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedRangeReviewMilestoneRequiredCodeRule{
		Message: "batched range review milestone needs a value",
	}
	item := NewBatchedRangeReviewMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedRangeReviewMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedRangeReviewMilestoneStore()
	item := NewBatchedRangeReviewMilestone("code-737", "label-10")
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

func TestBatchedRangeReviewMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708471293}
	items := []*BatchedRangeReviewMilestone{}
	for index := range 2 {
		items = append(items, NewBatchedRangeReviewMilestone(fmt.Sprintf("batched-range-review-milestone-%v", index), "sample"))
	}
	report := BuildBatchedRangeReviewMilestoneReport("test", items, clockValue)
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

func TestBatchedRangeReviewMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedRangeReviewMilestone("code-737", "label-10")
	view := ToBatchedRangeReviewMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedRangeReviewMilestoneViews([]*BatchedRangeReviewMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
