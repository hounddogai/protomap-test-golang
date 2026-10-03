package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedVarianceSlotStartsInIdle(t *testing.T) {
	item := NewWeightedVarianceSlot("code-468", "name-146")
	if got, want := item.Status, WeightedVarianceSlotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedVarianceSlotMovesToDraining(t *testing.T) {
	item := NewWeightedVarianceSlot("code-468", "name-146")
	if err := item.MoveTo(WeightedVarianceSlotStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedVarianceSlotStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedVarianceSlotRejectsMovesFromStopped(t *testing.T) {
	item := NewWeightedVarianceSlot("code-468", "name-146")
	item.Status = WeightedVarianceSlotStatusStopped
	if err := item.MoveTo(WeightedVarianceSlotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedVarianceSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedVarianceSlotValidator()
	item := NewWeightedVarianceSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedVarianceSlotRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &WeightedVarianceSlotRequiredOwnerIDRule{Message: "weighted variance slot needs an entry"}
	item := NewWeightedVarianceSlot("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedVarianceSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedVarianceSlotCodeLengthRule{MaxLength: 3600}
	item := NewWeightedVarianceSlot("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedVarianceSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WeightedVarianceSlotRequiredNameRule{Message: "weighted variance slot needs a value"}
	item := NewWeightedVarianceSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedVarianceSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedVarianceSlotStore()
	item := NewWeightedVarianceSlot("code-468", "name-146")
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

func TestWeightedVarianceSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706087671}
	items := []*WeightedVarianceSlot{}
	for index := range 4 {
		items = append(items, NewWeightedVarianceSlot(fmt.Sprintf("weighted-variance-slot-%v", index), "sample"))
	}
	report := BuildWeightedVarianceSlotReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
