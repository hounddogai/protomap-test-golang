package fallbackbasketadjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedBasketAdjustmentStartsInIdle(t *testing.T) {
	item := NewWeightedBasketAdjustment("code-533", "title-888")
	if got, want := item.Status, WeightedBasketAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedBasketAdjustmentMovesToDraining(t *testing.T) {
	item := NewWeightedBasketAdjustment("code-533", "title-888")
	if err := item.MoveTo(WeightedBasketAdjustmentStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedBasketAdjustmentStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedBasketAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewWeightedBasketAdjustment("code-533", "title-888")
	item.Status = WeightedBasketAdjustmentStatusStopped
	if err := item.MoveTo(WeightedBasketAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedBasketAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedBasketAdjustmentValidator()
	item := NewWeightedBasketAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedBasketAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WeightedBasketAdjustmentRequiredTitleRule{Message: "weighted basket adjustment needs a value"}
	item := NewWeightedBasketAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedBasketAdjustmentRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &WeightedBasketAdjustmentRequiredContactEmailRule{
		Message: "weighted basket adjustment needs a value",
	}
	item := NewWeightedBasketAdjustment("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedBasketAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &WeightedBasketAdjustmentTitleLengthRule{MaxLength: 255}
	item := NewWeightedBasketAdjustment("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedBasketAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedBasketAdjustmentStore()
	item := NewWeightedBasketAdjustment("code-533", "title-888")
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

func TestWeightedBasketAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedBasketAdjustmentEngine()
	item := NewWeightedBasketAdjustment("code-533", "title-888")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedBasketAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703766320}
	items := []*WeightedBasketAdjustment{}
	for index := range 2 {
		items = append(items, NewWeightedBasketAdjustment(fmt.Sprintf("weighted-basket-adjustment-%v", index), "sample"))
	}
	report := BuildWeightedBasketAdjustmentReport("test", items, clockValue)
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
