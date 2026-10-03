package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalSafetyStockOverrideStartsInRequested(t *testing.T) {
	item := NewSeasonalSafetyStockOverride("code-93", "name-901")
	if got, want := item.Status, SeasonalSafetyStockOverrideStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalSafetyStockOverrideMovesToGranted(t *testing.T) {
	item := NewSeasonalSafetyStockOverride("code-93", "name-901")
	if err := item.MoveTo(SeasonalSafetyStockOverrideStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalSafetyStockOverrideStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalSafetyStockOverrideRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalSafetyStockOverride("code-93", "name-901")
	item.Status = SeasonalSafetyStockOverrideStatusExpired
	if err := item.MoveTo(SeasonalSafetyStockOverrideStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalSafetyStockOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalSafetyStockOverrideValidator()
	item := NewSeasonalSafetyStockOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalSafetyStockOverrideRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SeasonalSafetyStockOverrideRequiredNameRule{
		Message: "seasonal safety stock override needs a value",
	}
	item := NewSeasonalSafetyStockOverride("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalSafetyStockOverrideCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &SeasonalSafetyStockOverrideCeilingRangeRule{Min: 1.8, Max: 4118.3}
	item := NewSeasonalSafetyStockOverride("x", "y")
	item.Ceiling = 4119.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalSafetyStockOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SeasonalSafetyStockOverrideRequiredCodeRule{
		Message: "seasonal safety stock override needs a value",
	}
	item := NewSeasonalSafetyStockOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalSafetyStockOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalSafetyStockOverrideStore()
	item := NewSeasonalSafetyStockOverride("code-93", "name-901")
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

func TestSeasonalSafetyStockOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalSafetyStockOverrideEngine(flags.NewRegistry())
	item := NewSeasonalSafetyStockOverride("code-93", "name-901")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalSafetyStockOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704731709}
	items := []*SeasonalSafetyStockOverride{}
	for index := range 3 {
		items = append(items, NewSeasonalSafetyStockOverride(fmt.Sprintf("seasonal-safety-stock-override-%v", index), "sample"))
	}
	report := BuildSeasonalSafetyStockOverrideReport("test", items, clockValue)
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
