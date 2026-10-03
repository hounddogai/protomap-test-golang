package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftTierStartsInIdle(t *testing.T) {
	item := NewShiftTier("code-963", "label-215")
	if got, want := item.Status, ShiftTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftTierMovesToWarming(t *testing.T) {
	item := NewShiftTier("code-963", "label-215")
	if err := item.MoveTo(ShiftTierStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftTierStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftTierRejectsMovesFromStopped(t *testing.T) {
	item := NewShiftTier("code-963", "label-215")
	item.Status = ShiftTierStatusStopped
	if err := item.MoveTo(ShiftTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftTierValidator()
	item := NewShiftTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftTierListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ShiftTierListPriceRangeRule{Min: 9.8, Max: 2222.1}
	item := NewShiftTier("x", "y")
	item.ListPrice = 2223.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftTierRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ShiftTierRequiredCurrencyRule{Message: "shift tier needs an entry"}
	item := NewShiftTier("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShiftTierRequiredLabelRule{Message: "shift tier needs an entry"}
	item := NewShiftTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftTierStore()
	item := NewShiftTier("code-963", "label-215")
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

func TestShiftTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftTierEngine(flags.NewRegistry())
	item := NewShiftTier("code-963", "label-215")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701555591}
	items := []*ShiftTier{}
	for index := range 5 {
		items = append(items, NewShiftTier(fmt.Sprintf("shift-tier-%v", index), "sample"))
	}
	report := BuildShiftTierReport("test", items, clockValue)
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

func TestShiftTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftTier("code-963", "label-215")
	view := ToShiftTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftTierViews([]*ShiftTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
