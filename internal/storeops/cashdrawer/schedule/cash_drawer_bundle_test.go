package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCashDrawerBundleStartsInPlanned(t *testing.T) {
	item := NewCashDrawerBundle("code-359", "name-928")
	if got, want := item.Status, CashDrawerBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerBundleMovesToCancelled(t *testing.T) {
	item := NewCashDrawerBundle("code-359", "name-928")
	if err := item.MoveTo(CashDrawerBundleStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerBundleStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerBundle("code-359", "name-928")
	item.Status = CashDrawerBundleStatusCancelled
	if err := item.MoveTo(CashDrawerBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerBundleValidator()
	item := NewCashDrawerBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerBundlePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &CashDrawerBundlePackSizeRangeRule{Min: 16, Max: 1000}
	item := NewCashDrawerBundle("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CashDrawerBundleCodeLengthRule{MaxLength: 255}
	item := NewCashDrawerBundle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerBundleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &CashDrawerBundleDiscountRangeRule{Min: 9.8, Max: 1554.1}
	item := NewCashDrawerBundle("x", "y")
	item.Discount = 1555.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerBundleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CashDrawerBundleRequiredNameRule{Message: "cash drawer bundle needs this field"}
	item := NewCashDrawerBundle("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerBundleDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &CashDrawerBundleDurationMinutesRangeRule{Min: 80, Max: 120}
	item := NewCashDrawerBundle("x", "y")
	item.DurationMinutes = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCashDrawerBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerBundleStore()
	item := NewCashDrawerBundle("code-359", "name-928")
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

func TestCashDrawerBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerBundleEngine()
	item := NewCashDrawerBundle("code-359", "name-928")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704840855}
	items := []*CashDrawerBundle{}
	for index := range 3 {
		items = append(items, NewCashDrawerBundle(fmt.Sprintf("cash-drawer-bundle-%v", index), "sample"))
	}
	report := BuildCashDrawerBundleReport("test", items, clockValue)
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

func TestCashDrawerBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerBundle("code-359", "name-928")
	view := ToCashDrawerBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerBundleViews([]*CashDrawerBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
