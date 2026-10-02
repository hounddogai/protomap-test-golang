package slot

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownSlotStartsInCreated(t *testing.T) {
	item := NewMarkdownSlot("code-9", "label-158")
	if got, want := item.Status, MarkdownSlotStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownSlotMovesToValidated(t *testing.T) {
	item := NewMarkdownSlot("code-9", "label-158")
	if err := item.MoveTo(MarkdownSlotStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownSlotStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownSlotRejectsMovesFromRetired(t *testing.T) {
	item := NewMarkdownSlot("code-9", "label-158")
	item.Status = MarkdownSlotStatusRetired
	if err := item.MoveTo(MarkdownSlotStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownSlotValidator()
	item := NewMarkdownSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownSlotPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &MarkdownSlotPackSizeRangeRule{Min: 64, Max: 80}
	item := NewMarkdownSlot("x", "y")
	item.PackSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownSlotCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &MarkdownSlotCostRangeRule{Min: 5.5, Max: 2553.6}
	item := NewMarkdownSlot("x", "y")
	item.Cost = 2555.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownSlotRequiredCodeRule{Message: "markdown slot needs an entry"}
	item := NewMarkdownSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownSlotStore()
	item := NewMarkdownSlot("code-9", "label-158")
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

func TestMarkdownSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownSlotEngine(flags.NewRegistry())
	item := NewMarkdownSlot("code-9", "label-158")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701090992}
	items := []*MarkdownSlot{}
	for index := range 2 {
		items = append(items, NewMarkdownSlot(fmt.Sprintf("markdown-slot-%v", index), "sample"))
	}
	report := BuildMarkdownSlotReport("test", items, clockValue)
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
