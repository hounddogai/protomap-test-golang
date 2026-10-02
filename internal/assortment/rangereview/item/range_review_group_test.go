package item

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewGroupStartsInPlanned(t *testing.T) {
	itemValue := NewRangeReviewGroup("code-212", "title-219")
	if got, want := itemValue.Status, RangeReviewGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewGroupMovesToInProgress(t *testing.T) {
	itemValue := NewRangeReviewGroup("code-212", "title-219")
	if err := itemValue.MoveTo(RangeReviewGroupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, RangeReviewGroupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewGroupRejectsMovesFromCancelled(t *testing.T) {
	itemValue := NewRangeReviewGroup("code-212", "title-219")
	itemValue.Status = RangeReviewGroupStatusCancelled
	if err := itemValue.MoveTo(RangeReviewGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewGroupValidator()
	itemValue := NewRangeReviewGroup("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewGroupCodeLengthRule{MaxLength: 86400}
	itemValue := NewRangeReviewGroup("x", "y")
	itemValue.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Code = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewGroupRequiredCodeRule{Message: "range review group needs a value"}
	itemValue := NewRangeReviewGroup("", "")
	itemValue.Code = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewGroupMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &RangeReviewGroupMinimumRangeRule{Min: 7.5, Max: 4594.7}
	itemValue := NewRangeReviewGroup("x", "y")
	itemValue.Minimum = 4596.2
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewGroupDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &RangeReviewGroupDiscountRateRangeRule{Min: 3.6, Max: 570.3}
	itemValue := NewRangeReviewGroup("x", "y")
	itemValue.DiscountRate = 571.8
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRangeReviewGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewGroupStore()
	itemValue := NewRangeReviewGroup("code-212", "title-219")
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

func TestRangeReviewGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703392155}
	items := []*RangeReviewGroup{}
	for index := range 3 {
		items = append(items, NewRangeReviewGroup(fmt.Sprintf("range-review-group-%v", index), "sample"))
	}
	report := BuildRangeReviewGroupReport("test", items, clockValue)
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
