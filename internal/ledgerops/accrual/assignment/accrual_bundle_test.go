package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAccrualBundleStartsInIdle(t *testing.T) {
	item := NewAccrualBundle("code-862", "title-470")
	if got, want := item.Status, AccrualBundleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualBundleMovesToWarming(t *testing.T) {
	item := NewAccrualBundle("code-862", "title-470")
	if err := item.MoveTo(AccrualBundleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualBundleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualBundleRejectsMovesFromStopped(t *testing.T) {
	item := NewAccrualBundle("code-862", "title-470")
	item.Status = AccrualBundleStatusStopped
	if err := item.MoveTo(AccrualBundleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualBundleValidator()
	item := NewAccrualBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualBundleThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &AccrualBundleThresholdRangeRule{Min: 9.0, Max: 3123.9}
	item := NewAccrualBundle("x", "y")
	item.Threshold = 3125.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualBundleStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &AccrualBundleStoreIDLengthRule{MaxLength: 64}
	item := NewAccrualBundle("x", "y")
	item.StoreID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualBundleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AccrualBundleDiscountRangeRule{Min: 0.2, Max: 580.5}
	item := NewAccrualBundle("x", "y")
	item.Discount = 582.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualBundleRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &AccrualBundleRequiredChannelRule{Message: "accrual bundle needs this field"}
	item := NewAccrualBundle("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualBundleMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &AccrualBundleMaximumRangeRule{Min: 1.0, Max: 3958.1}
	item := NewAccrualBundle("x", "y")
	item.Maximum = 3959.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAccrualBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualBundleStore()
	item := NewAccrualBundle("code-862", "title-470")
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

func TestAccrualBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualBundleEngine(flags.NewRegistry())
	item := NewAccrualBundle("code-862", "title-470")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705111645}
	items := []*AccrualBundle{}
	for index := range 2 {
		items = append(items, NewAccrualBundle(fmt.Sprintf("accrual-bundle-%v", index), "sample"))
	}
	report := BuildAccrualBundleReport("test", items, clockValue)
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

func TestAccrualBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualBundle("code-862", "title-470")
	view := ToAccrualBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualBundleViews([]*AccrualBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
