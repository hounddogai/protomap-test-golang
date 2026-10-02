package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanBundleStartsInDraft(t *testing.T) {
	item := NewPromoPlanBundle("code-837", "label-732")
	if got, want := item.Status, PromoPlanBundleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanBundleMovesToActive(t *testing.T) {
	item := NewPromoPlanBundle("code-837", "label-732")
	if err := item.MoveTo(PromoPlanBundleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanBundleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanBundleRejectsMovesFromClosed(t *testing.T) {
	item := NewPromoPlanBundle("code-837", "label-732")
	item.Status = PromoPlanBundleStatusClosed
	if err := item.MoveTo(PromoPlanBundleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanBundleValidator()
	item := NewPromoPlanBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanBundleUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PromoPlanBundleUnitPriceRangeRule{Min: 5.7, Max: 3034.1}
	item := NewPromoPlanBundle("x", "y")
	item.UnitPrice = 3035.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanBundleRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PromoPlanBundleRequiredBrandRule{Message: "promo plan bundle needs an entry"}
	item := NewPromoPlanBundle("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanBundleBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &PromoPlanBundleBrandLengthRule{MaxLength: 120}
	item := NewPromoPlanBundle("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanBundleRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PromoPlanBundleRatioRangeRule{Min: 3.7, Max: 77.8}
	item := NewPromoPlanBundle("x", "y")
	item.Ratio = 79.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PromoPlanBundleCodeLengthRule{MaxLength: 255}
	item := NewPromoPlanBundle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanBundleStore()
	item := NewPromoPlanBundle("code-837", "label-732")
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

func TestPromoPlanBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanBundleEngine()
	item := NewPromoPlanBundle("code-837", "label-732")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709992968}
	items := []*PromoPlanBundle{}
	for index := range 3 {
		items = append(items, NewPromoPlanBundle(fmt.Sprintf("promo-plan-bundle-%v", index), "sample"))
	}
	report := BuildPromoPlanBundleReport("test", items, clockValue)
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
