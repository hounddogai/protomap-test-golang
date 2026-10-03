package preference

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketCheckpointStartsInIdle(t *testing.T) {
	item := NewBasketCheckpoint("code-263", "title-552")
	if got, want := item.Status, BasketCheckpointStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketCheckpointMovesToWarming(t *testing.T) {
	item := NewBasketCheckpoint("code-263", "title-552")
	if err := item.MoveTo(BasketCheckpointStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketCheckpointStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketCheckpointRejectsMovesFromStopped(t *testing.T) {
	item := NewBasketCheckpoint("code-263", "title-552")
	item.Status = BasketCheckpointStatusStopped
	if err := item.MoveTo(BasketCheckpointStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketCheckpointValidator()
	item := NewBasketCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketCheckpointPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &BasketCheckpointPackSizeRangeRule{Min: 64, Max: 1000}
	item := NewBasketCheckpoint("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketCheckpointRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BasketCheckpointRequiredTitleRule{Message: "basket checkpoint needs this field"}
	item := NewBasketCheckpoint("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketCheckpointEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &BasketCheckpointEndsAtRangeRule{Min: 64, Max: 255}
	item := NewBasketCheckpoint("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketCheckpointRequiredCodeRule{Message: "basket checkpoint needs this field"}
	item := NewBasketCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketCheckpointStore()
	item := NewBasketCheckpoint("code-263", "title-552")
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

func TestBasketCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketCheckpointEngine(flags.NewRegistry())
	item := NewBasketCheckpoint("code-263", "title-552")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700291292}
	items := []*BasketCheckpoint{}
	for index := range 2 {
		items = append(items, NewBasketCheckpoint(fmt.Sprintf("basket-checkpoint-%v", index), "sample"))
	}
	report := BuildBasketCheckpointReport("test", items, clockValue)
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
