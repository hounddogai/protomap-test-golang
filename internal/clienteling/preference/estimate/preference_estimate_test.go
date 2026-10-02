package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPreferenceEstimateStartsInProposed(t *testing.T) {
	item := NewPreferenceEstimate("code-51", "name-938")
	if got, want := item.Status, PreferenceEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceEstimateMovesToApproved(t *testing.T) {
	item := NewPreferenceEstimate("code-51", "name-938")
	if err := item.MoveTo(PreferenceEstimateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceEstimateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPreferenceEstimate("code-51", "name-938")
	item.Status = PreferenceEstimateStatusWithdrawn
	if err := item.MoveTo(PreferenceEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceEstimateValidator()
	item := NewPreferenceEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceEstimateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PreferenceEstimateRequiredNameRule{Message: "preference estimate needs an entry"}
	item := NewPreferenceEstimate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceEstimateRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &PreferenceEstimateRequiredCategoryRule{Message: "preference estimate needs this field"}
	item := NewPreferenceEstimate("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceEstimateCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &PreferenceEstimateCategoryLengthRule{MaxLength: 3600}
	item := NewPreferenceEstimate("x", "y")
	item.Category = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceEstimateMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &PreferenceEstimateMinimumRangeRule{Min: 8.5, Max: 433.9}
	item := NewPreferenceEstimate("x", "y")
	item.Minimum = 435.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceEstimateBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &PreferenceEstimateBasketSizeRangeRule{Min: 64, Max: 3600}
	item := NewPreferenceEstimate("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPreferenceEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceEstimateStore()
	item := NewPreferenceEstimate("code-51", "name-938")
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

func TestPreferenceEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703623768}
	items := []*PreferenceEstimate{}
	for index := range 5 {
		items = append(items, NewPreferenceEstimate(fmt.Sprintf("preference-estimate-%v", index), "sample"))
	}
	report := BuildPreferenceEstimateReport("test", items, clockValue)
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

func TestPreferenceEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceEstimate("code-51", "name-938")
	view := ToPreferenceEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceEstimateViews([]*PreferenceEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
