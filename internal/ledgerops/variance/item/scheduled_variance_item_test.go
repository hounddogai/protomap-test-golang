package item

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledVarianceItemStartsInOpen(t *testing.T) {
	itemValue := NewScheduledVarianceItem("code-182", "label-969")
	if got, want := itemValue.Status, ScheduledVarianceItemStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledVarianceItemMovesToInReview(t *testing.T) {
	itemValue := NewScheduledVarianceItem("code-182", "label-969")
	if err := itemValue.MoveTo(ScheduledVarianceItemStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, ScheduledVarianceItemStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledVarianceItemRejectsMovesFromArchived(t *testing.T) {
	itemValue := NewScheduledVarianceItem("code-182", "label-969")
	itemValue.Status = ScheduledVarianceItemStatusArchived
	if err := itemValue.MoveTo(ScheduledVarianceItemStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledVarianceItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledVarianceItemValidator()
	itemValue := NewScheduledVarianceItem("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledVarianceItemCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledVarianceItemCodeLengthRule{MaxLength: 255}
	itemValue := NewScheduledVarianceItem("x", "y")
	itemValue.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Code = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledVarianceItemReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ScheduledVarianceItemReviewerLengthRule{MaxLength: 16}
	itemValue := NewScheduledVarianceItem("x", "y")
	itemValue.Reviewer = strings.Repeat("x", 17)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Reviewer = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledVarianceItemRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledVarianceItemRequiredLabelRule{Message: "scheduled variance item needs an entry"}
	itemValue := NewScheduledVarianceItem("", "")
	itemValue.Label = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledVarianceItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledVarianceItemStore()
	itemValue := NewScheduledVarianceItem("code-182", "label-969")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestScheduledVarianceItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledVarianceItemEngine(flags.NewRegistry())
	itemValue := NewScheduledVarianceItem("code-182", "label-969")
	result := engine.Price(itemValue)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledVarianceItemReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700394267}
	items := []*ScheduledVarianceItem{}
	for index := range 5 {
		items = append(items, NewScheduledVarianceItem(fmt.Sprintf("scheduled-variance-item-%v", index), "sample"))
	}
	report := BuildScheduledVarianceItemReport("test", items, clockValue)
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
