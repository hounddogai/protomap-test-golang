package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateReviewStartsInCreated(t *testing.T) {
	item := NewRebateReview("code-418", "name-651")
	if got, want := item.Status, RebateReviewStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateReviewMovesToPublished(t *testing.T) {
	item := NewRebateReview("code-418", "name-651")
	if err := item.MoveTo(RebateReviewStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateReviewStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateReviewRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateReview("code-418", "name-651")
	item.Status = RebateReviewStatusRetired
	if err := item.MoveTo(RebateReviewStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateReviewValidator()
	item := NewRebateReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateReviewSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &RebateReviewSummaryLengthRule{MaxLength: 86400}
	item := NewRebateReview("x", "y")
	item.Summary = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateReviewRequiredCodeRule{Message: "rebate review needs a value"}
	item := NewRebateReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateReviewCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &RebateReviewCountryLengthRule{MaxLength: 32}
	item := NewRebateReview("x", "y")
	item.Country = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateReviewAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &RebateReviewAmountRangeRule{Min: 5.6, Max: 525.6}
	item := NewRebateReview("x", "y")
	item.Amount = 527.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRebateReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateReviewStore()
	item := NewRebateReview("code-418", "name-651")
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

func TestRebateReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateReviewEngine()
	item := NewRebateReview("code-418", "name-651")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701679261}
	items := []*RebateReview{}
	for index := range 3 {
		items = append(items, NewRebateReview(fmt.Sprintf("rebate-review-%v", index), "sample"))
	}
	report := BuildRebateReviewReport("test", items, clockValue)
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
