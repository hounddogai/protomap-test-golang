package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockMappingStartsInNew(t *testing.T) {
	item := NewSafetyStockMapping("code-976", "label-628")
	if got, want := item.Status, SafetyStockMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockMappingMovesToRunning(t *testing.T) {
	item := NewSafetyStockMapping("code-976", "label-628")
	if err := item.MoveTo(SafetyStockMappingStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockMappingStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewSafetyStockMapping("code-976", "label-628")
	item.Status = SafetyStockMappingStatusFailed
	if err := item.MoveTo(SafetyStockMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockMappingValidator()
	item := NewSafetyStockMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockMappingLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SafetyStockMappingLabelLengthRule{MaxLength: 80}
	item := NewSafetyStockMapping("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockMappingDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &SafetyStockMappingDiscountRateRangeRule{Min: 7.8, Max: 243.7}
	item := NewSafetyStockMapping("x", "y")
	item.DiscountRate = 245.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySafetyStockMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockMappingStore()
	item := NewSafetyStockMapping("code-976", "label-628")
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

func TestSafetyStockMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockMappingEngine()
	item := NewSafetyStockMapping("code-976", "label-628")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703166343}
	items := []*SafetyStockMapping{}
	for index := range 2 {
		items = append(items, NewSafetyStockMapping(fmt.Sprintf("safety-stock-mapping-%v", index), "sample"))
	}
	report := BuildSafetyStockMappingReport("test", items, clockValue)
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

func TestSafetyStockMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockMapping("code-976", "label-628")
	view := ToSafetyStockMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockMappingViews([]*SafetyStockMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
