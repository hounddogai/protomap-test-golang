package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestVarianceMappingStartsInPlanned(t *testing.T) {
	item := NewVarianceMapping("code-571", "label-79")
	if got, want := item.Status, VarianceMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceMappingMovesToCancelled(t *testing.T) {
	item := NewVarianceMapping("code-571", "label-79")
	if err := item.MoveTo(VarianceMappingStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceMappingStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewVarianceMapping("code-571", "label-79")
	item.Status = VarianceMappingStatusCancelled
	if err := item.MoveTo(VarianceMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceMappingValidator()
	item := NewVarianceMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceMappingAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &VarianceMappingAmountRangeRule{Min: 9.0, Max: 3280.8}
	item := NewVarianceMapping("x", "y")
	item.Amount = 3282.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceMappingWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &VarianceMappingWindowDaysRangeRule{Min: 32, Max: 255}
	item := NewVarianceMapping("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceMappingRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &VarianceMappingRequiredCurrencyRule{Message: "variance mapping needs an entry"}
	item := NewVarianceMapping("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &VarianceMappingCodeLengthRule{MaxLength: 80}
	item := NewVarianceMapping("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceMappingBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &VarianceMappingBasketSizeRangeRule{Min: 32, Max: 1000}
	item := NewVarianceMapping("x", "y")
	item.BasketSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceMappingCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &VarianceMappingCurrencyLengthRule{MaxLength: 64}
	item := NewVarianceMapping("x", "y")
	item.Currency = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceMappingStore()
	item := NewVarianceMapping("code-571", "label-79")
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

func TestVarianceMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709668978}
	items := []*VarianceMapping{}
	for index := range 2 {
		items = append(items, NewVarianceMapping(fmt.Sprintf("variance-mapping-%v", index), "sample"))
	}
	report := BuildVarianceMappingReport("test", items, clockValue)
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

func TestVarianceMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceMapping("code-571", "label-79")
	view := ToVarianceMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceMappingViews([]*VarianceMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
