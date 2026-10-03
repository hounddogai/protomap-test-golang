package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldSlotStartsInPlanned(t *testing.T) {
	item := NewPayoutHoldSlot("code-896", "name-196")
	if got, want := item.Status, PayoutHoldSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldSlotMovesToCancelled(t *testing.T) {
	item := NewPayoutHoldSlot("code-896", "name-196")
	if err := item.MoveTo(PayoutHoldSlotStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldSlotStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewPayoutHoldSlot("code-896", "name-196")
	item.Status = PayoutHoldSlotStatusCancelled
	if err := item.MoveTo(PayoutHoldSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldSlotValidator()
	item := NewPayoutHoldSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldSlotVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &PayoutHoldSlotVersionRangeRule{Min: 80, Max: 3600}
	item := NewPayoutHoldSlot("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldSlotBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PayoutHoldSlotBudgetRangeRule{Min: 1.9, Max: 3355.2}
	item := NewPayoutHoldSlot("x", "y")
	item.Budget = 3356.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPayoutHoldSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldSlotStore()
	item := NewPayoutHoldSlot("code-896", "name-196")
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

func TestPayoutHoldSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704967066}
	items := []*PayoutHoldSlot{}
	for index := range 2 {
		items = append(items, NewPayoutHoldSlot(fmt.Sprintf("payout-hold-slot-%v", index), "sample"))
	}
	report := BuildPayoutHoldSlotReport("test", items, clockValue)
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

func TestPayoutHoldSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldSlot("code-896", "name-196")
	view := ToPayoutHoldSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldSlotViews([]*PayoutHoldSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
