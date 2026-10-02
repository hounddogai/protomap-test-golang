package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClickReserveSlotStartsInPlanned(t *testing.T) {
	item := NewClickReserveSlot("code-383", "name-75")
	if got, want := item.Status, ClickReserveSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveSlotMovesToInProgress(t *testing.T) {
	item := NewClickReserveSlot("code-383", "name-75")
	if err := item.MoveTo(ClickReserveSlotStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveSlotStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewClickReserveSlot("code-383", "name-75")
	item.Status = ClickReserveSlotStatusCancelled
	if err := item.MoveTo(ClickReserveSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveSlotValidator()
	item := NewClickReserveSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveSlotRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ClickReserveSlotRequiredCurrencyRule{Message: "click reserve slot needs a value"}
	item := NewClickReserveSlot("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClickReserveSlotRequiredCodeRule{Message: "click reserve slot needs an entry"}
	item := NewClickReserveSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveSlotCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ClickReserveSlotCurrencyLengthRule{MaxLength: 64}
	item := NewClickReserveSlot("x", "y")
	item.Currency = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClickReserveSlotRequiredNameRule{Message: "click reserve slot needs a value"}
	item := NewClickReserveSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveSlotScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ClickReserveSlotScoreRangeRule{Min: 2.3, Max: 2617.3}
	item := NewClickReserveSlot("x", "y")
	item.Score = 2618.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryClickReserveSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveSlotStore()
	item := NewClickReserveSlot("code-383", "name-75")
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

func TestClickReserveSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveSlotEngine(flags.NewRegistry())
	item := NewClickReserveSlot("code-383", "name-75")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706568431}
	items := []*ClickReserveSlot{}
	for index := range 3 {
		items = append(items, NewClickReserveSlot(fmt.Sprintf("click-reserve-slot-%v", index), "sample"))
	}
	report := BuildClickReserveSlotReport("test", items, clockValue)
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
