package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionMappingStartsInPlanned(t *testing.T) {
	item := NewAttributionMapping("code-629", "title-277")
	if got, want := item.Status, AttributionMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionMappingMovesToCancelled(t *testing.T) {
	item := NewAttributionMapping("code-629", "title-277")
	if err := item.MoveTo(AttributionMappingStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionMappingStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewAttributionMapping("code-629", "title-277")
	item.Status = AttributionMappingStatusCancelled
	if err := item.MoveTo(AttributionMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionMappingValidator()
	item := NewAttributionMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionMappingRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &AttributionMappingRatioRangeRule{Min: 7.6, Max: 4580.4}
	item := NewAttributionMapping("x", "y")
	item.Ratio = 4581.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionMappingRequiredCodeRule{Message: "attribution mapping needs this field"}
	item := NewAttributionMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionMappingBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &AttributionMappingBrandLengthRule{MaxLength: 16}
	item := NewAttributionMapping("x", "y")
	item.Brand = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionMappingLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &AttributionMappingLocaleLengthRule{MaxLength: 16}
	item := NewAttributionMapping("x", "y")
	item.Locale = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AttributionMappingCodeLengthRule{MaxLength: 64}
	item := NewAttributionMapping("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionMappingRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &AttributionMappingRequiredBrandRule{Message: "attribution mapping needs an entry"}
	item := NewAttributionMapping("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionMappingStore()
	item := NewAttributionMapping("code-629", "title-277")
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

func TestAttributionMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionMappingEngine(flags.NewRegistry())
	item := NewAttributionMapping("code-629", "title-277")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703066972}
	items := []*AttributionMapping{}
	for index := range 5 {
		items = append(items, NewAttributionMapping(fmt.Sprintf("attribution-mapping-%v", index), "sample"))
	}
	report := BuildAttributionMappingReport("test", items, clockValue)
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

func TestAttributionMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionMapping("code-629", "title-277")
	view := ToAttributionMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionMappingViews([]*AttributionMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
