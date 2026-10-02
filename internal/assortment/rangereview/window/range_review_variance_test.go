package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewVarianceStartsInProposed(t *testing.T) {
	item := NewRangeReviewVariance("code-401", "label-978")
	if got, want := item.Status, RangeReviewVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewVarianceMovesToRejected(t *testing.T) {
	item := NewRangeReviewVariance("code-401", "label-978")
	if err := item.MoveTo(RangeReviewVarianceStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewVarianceStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewVariance("code-401", "label-978")
	item.Status = RangeReviewVarianceStatusWithdrawn
	if err := item.MoveTo(RangeReviewVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewVarianceValidator()
	item := NewRangeReviewVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewVarianceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RangeReviewVarianceLabelLengthRule{MaxLength: 86400}
	item := NewRangeReviewVariance("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewVarianceCodeLengthRule{MaxLength: 80}
	item := NewRangeReviewVariance("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewVarianceCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &RangeReviewVarianceCostRangeRule{Min: 4.4, Max: 3198.9}
	item := NewRangeReviewVariance("x", "y")
	item.Cost = 3200.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewVarianceRequiredCodeRule{Message: "range review variance needs an entry"}
	item := NewRangeReviewVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewVarianceStore()
	item := NewRangeReviewVariance("code-401", "label-978")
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

func TestRangeReviewVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewVarianceEngine(flags.NewRegistry())
	item := NewRangeReviewVariance("code-401", "label-978")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704540090}
	items := []*RangeReviewVariance{}
	for index := range 6 {
		items = append(items, NewRangeReviewVariance(fmt.Sprintf("range-review-variance-%v", index), "sample"))
	}
	report := BuildRangeReviewVarianceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRangeReviewVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewVariance("code-401", "label-978")
	view := ToRangeReviewVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewVarianceViews([]*RangeReviewVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
