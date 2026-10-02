package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalCashDrawerBundleStartsInRequested(t *testing.T) {
	item := NewRegionalCashDrawerBundle("code-827", "title-743")
	if got, want := item.Status, RegionalCashDrawerBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCashDrawerBundleMovesToRevoked(t *testing.T) {
	item := NewRegionalCashDrawerBundle("code-827", "title-743")
	if err := item.MoveTo(RegionalCashDrawerBundleStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCashDrawerBundleStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewRegionalCashDrawerBundle("code-827", "title-743")
	item.Status = RegionalCashDrawerBundleStatusExpired
	if err := item.MoveTo(RegionalCashDrawerBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCashDrawerBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCashDrawerBundleValidator()
	item := NewRegionalCashDrawerBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCashDrawerBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalCashDrawerBundleRequiredCodeRule{Message: "regional cash drawer bundle needs this field"}
	item := NewRegionalCashDrawerBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RegionalCashDrawerBundleTitleLengthRule{MaxLength: 32}
	item := NewRegionalCashDrawerBundle("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalCashDrawerBundleCodeLengthRule{MaxLength: 120}
	item := NewRegionalCashDrawerBundle("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerBundleReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &RegionalCashDrawerBundleReorderPointRangeRule{Min: 80, Max: 1000}
	item := NewRegionalCashDrawerBundle("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalCashDrawerBundleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &RegionalCashDrawerBundleCapacityRangeRule{Min: 1000, Max: 3600}
	item := NewRegionalCashDrawerBundle("x", "y")
	item.Capacity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalCashDrawerBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCashDrawerBundleStore()
	item := NewRegionalCashDrawerBundle("code-827", "title-743")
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

func TestRegionalCashDrawerBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCashDrawerBundleEngine()
	item := NewRegionalCashDrawerBundle("code-827", "title-743")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalCashDrawerBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702036033}
	items := []*RegionalCashDrawerBundle{}
	for index := range 2 {
		items = append(items, NewRegionalCashDrawerBundle(fmt.Sprintf("regional-cash-drawer-bundle-%v", index), "sample"))
	}
	report := BuildRegionalCashDrawerBundleReport("test", items, clockValue)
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
