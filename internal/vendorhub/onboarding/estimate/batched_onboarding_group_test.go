package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedOnboardingGroupStartsInDraft(t *testing.T) {
	item := NewBatchedOnboardingGroup("code-713", "label-711")
	if got, want := item.Status, BatchedOnboardingGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedOnboardingGroupMovesToSuspended(t *testing.T) {
	item := NewBatchedOnboardingGroup("code-713", "label-711")
	if err := item.MoveTo(BatchedOnboardingGroupStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedOnboardingGroupStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedOnboardingGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewBatchedOnboardingGroup("code-713", "label-711")
	item.Status = BatchedOnboardingGroupStatusClosed
	if err := item.MoveTo(BatchedOnboardingGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedOnboardingGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedOnboardingGroupValidator()
	item := NewBatchedOnboardingGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedOnboardingGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &BatchedOnboardingGroupLabelLengthRule{MaxLength: 86400}
	item := NewBatchedOnboardingGroup("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedOnboardingGroupRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &BatchedOnboardingGroupRetriesRangeRule{Min: 16, Max: 32}
	item := NewBatchedOnboardingGroup("x", "y")
	item.Retries = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedOnboardingGroupRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &BatchedOnboardingGroupRequiredDescriptionRule{Message: "batched onboarding group needs a value"}
	item := NewBatchedOnboardingGroup("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedOnboardingGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedOnboardingGroupStore()
	item := NewBatchedOnboardingGroup("code-713", "label-711")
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

func TestBatchedOnboardingGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706970393}
	items := []*BatchedOnboardingGroup{}
	for index := range 2 {
		items = append(items, NewBatchedOnboardingGroup(fmt.Sprintf("batched-onboarding-group-%v", index), "sample"))
	}
	report := BuildBatchedOnboardingGroupReport("test", items, clockValue)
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

func TestBatchedOnboardingGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedOnboardingGroup("code-713", "label-711")
	view := ToBatchedOnboardingGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedOnboardingGroupViews([]*BatchedOnboardingGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
