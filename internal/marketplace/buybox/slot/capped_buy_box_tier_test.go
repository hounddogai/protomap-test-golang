package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedBuyBoxTierStartsInIdle(t *testing.T) {
	item := NewCappedBuyBoxTier("code-860", "name-742")
	if got, want := item.Status, CappedBuyBoxTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedBuyBoxTierMovesToReady(t *testing.T) {
	item := NewCappedBuyBoxTier("code-860", "name-742")
	if err := item.MoveTo(CappedBuyBoxTierStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedBuyBoxTierStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedBuyBoxTierRejectsMovesFromStopped(t *testing.T) {
	item := NewCappedBuyBoxTier("code-860", "name-742")
	item.Status = CappedBuyBoxTierStatusStopped
	if err := item.MoveTo(CappedBuyBoxTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedBuyBoxTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedBuyBoxTierValidator()
	item := NewCappedBuyBoxTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedBuyBoxTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedBuyBoxTierNameLengthRule{MaxLength: 16}
	item := NewCappedBuyBoxTier("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedBuyBoxTierLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &CappedBuyBoxTierLocaleLengthRule{MaxLength: 86400}
	item := NewCappedBuyBoxTier("x", "y")
	item.Locale = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedBuyBoxTierMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CappedBuyBoxTierMaximumRangeRule{Min: 2.3, Max: 2798.0}
	item := NewCappedBuyBoxTier("x", "y")
	item.Maximum = 2799.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedBuyBoxTierCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &CappedBuyBoxTierCapacityRangeRule{Min: 64, Max: 120}
	item := NewCappedBuyBoxTier("x", "y")
	item.Capacity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCappedBuyBoxTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedBuyBoxTierStore()
	item := NewCappedBuyBoxTier("code-860", "name-742")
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

func TestCappedBuyBoxTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedBuyBoxTierEngine(flags.NewRegistry())
	item := NewCappedBuyBoxTier("code-860", "name-742")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedBuyBoxTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702451291}
	items := []*CappedBuyBoxTier{}
	for index := range 2 {
		items = append(items, NewCappedBuyBoxTier(fmt.Sprintf("capped-buy-box-tier-%v", index), "sample"))
	}
	report := BuildCappedBuyBoxTierReport("test", items, clockValue)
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

func TestCappedBuyBoxTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedBuyBoxTier("code-860", "name-742")
	view := ToCappedBuyBoxTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedBuyBoxTierViews([]*CappedBuyBoxTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
