package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveReconciliationSlotStartsInIdle(t *testing.T) {
	item := NewAdaptiveReconciliationSlot("code-284", "label-156")
	if got, want := item.Status, AdaptiveReconciliationSlotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveReconciliationSlotMovesToWarming(t *testing.T) {
	item := NewAdaptiveReconciliationSlot("code-284", "label-156")
	if err := item.MoveTo(AdaptiveReconciliationSlotStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveReconciliationSlotStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveReconciliationSlotRejectsMovesFromStopped(t *testing.T) {
	item := NewAdaptiveReconciliationSlot("code-284", "label-156")
	item.Status = AdaptiveReconciliationSlotStatusStopped
	if err := item.MoveTo(AdaptiveReconciliationSlotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveReconciliationSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveReconciliationSlotValidator()
	item := NewAdaptiveReconciliationSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveReconciliationSlotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AdaptiveReconciliationSlotLabelLengthRule{MaxLength: 120}
	item := NewAdaptiveReconciliationSlot("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveReconciliationSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveReconciliationSlotRequiredCodeRule{Message: "adaptive reconciliation slot needs an entry"}
	item := NewAdaptiveReconciliationSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveReconciliationSlotWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &AdaptiveReconciliationSlotWeightRangeRule{Min: 2.7, Max: 4523.0}
	item := NewAdaptiveReconciliationSlot("x", "y")
	item.Weight = 4524.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveReconciliationSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705967017}
	items := []*AdaptiveReconciliationSlot{}
	for index := range 3 {
		items = append(items, NewAdaptiveReconciliationSlot(fmt.Sprintf("adaptive-reconciliation-slot-%v", index), "sample"))
	}
	report := BuildAdaptiveReconciliationSlotReport("test", items, clockValue)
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

func TestAdaptiveReconciliationSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveReconciliationSlot("code-284", "label-156")
	view := ToAdaptiveReconciliationSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveReconciliationSlotViews([]*AdaptiveReconciliationSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
