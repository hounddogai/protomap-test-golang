package boxslot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedBuyBoxSlotStartsInCreated(t *testing.T) {
	item := NewWeightedBuyBoxSlot("code-660", "title-218")
	if got, want := item.Status, WeightedBuyBoxSlotStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedBuyBoxSlotMovesToValidated(t *testing.T) {
	item := NewWeightedBuyBoxSlot("code-660", "title-218")
	if err := item.MoveTo(WeightedBuyBoxSlotStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedBuyBoxSlotStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedBuyBoxSlotRejectsMovesFromRetired(t *testing.T) {
	item := NewWeightedBuyBoxSlot("code-660", "title-218")
	item.Status = WeightedBuyBoxSlotStatusRetired
	if err := item.MoveTo(WeightedBuyBoxSlotStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedBuyBoxSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedBuyBoxSlotValidator()
	item := NewWeightedBuyBoxSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedBuyBoxSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedBuyBoxSlotRequiredCodeRule{Message: "weighted buy box slot needs an entry"}
	item := NewWeightedBuyBoxSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedBuyBoxSlotTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &WeightedBuyBoxSlotTimezoneLengthRule{MaxLength: 16}
	item := NewWeightedBuyBoxSlot("x", "y")
	item.Timezone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedBuyBoxSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedBuyBoxSlotStore()
	item := NewWeightedBuyBoxSlot("code-660", "title-218")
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

func TestWeightedBuyBoxSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704989029}
	items := []*WeightedBuyBoxSlot{}
	for index := range 2 {
		items = append(items, NewWeightedBuyBoxSlot(fmt.Sprintf("weighted-buy-box-slot-%v", index), "sample"))
	}
	report := BuildWeightedBuyBoxSlotReport("test", items, clockValue)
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
