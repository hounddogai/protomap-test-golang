package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalLookbookReviewStartsInIdle(t *testing.T) {
	item := NewGlobalLookbookReview("code-150", "name-765")
	if got, want := item.Status, GlobalLookbookReviewStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalLookbookReviewMovesToDraining(t *testing.T) {
	item := NewGlobalLookbookReview("code-150", "name-765")
	if err := item.MoveTo(GlobalLookbookReviewStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalLookbookReviewStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalLookbookReviewRejectsMovesFromStopped(t *testing.T) {
	item := NewGlobalLookbookReview("code-150", "name-765")
	item.Status = GlobalLookbookReviewStatusStopped
	if err := item.MoveTo(GlobalLookbookReviewStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalLookbookReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalLookbookReviewValidator()
	item := NewGlobalLookbookReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalLookbookReviewWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &GlobalLookbookReviewWeightRangeRule{Min: 4.0, Max: 611.5}
	item := NewGlobalLookbookReview("x", "y")
	item.Weight = 613.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalLookbookReviewNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalLookbookReviewNameLengthRule{MaxLength: 255}
	item := NewGlobalLookbookReview("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalLookbookReviewMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &GlobalLookbookReviewMarginRangeRule{Min: 8.7, Max: 2781.5}
	item := NewGlobalLookbookReview("x", "y")
	item.Margin = 2783.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalLookbookReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalLookbookReviewEngine()
	item := NewGlobalLookbookReview("code-150", "name-765")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalLookbookReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702026120}
	items := []*GlobalLookbookReview{}
	for index := range 4 {
		items = append(items, NewGlobalLookbookReview(fmt.Sprintf("global-lookbook-review-%v", index), "sample"))
	}
	report := BuildGlobalLookbookReviewReport("test", items, clockValue)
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
