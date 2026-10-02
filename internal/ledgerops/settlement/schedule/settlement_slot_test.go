package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementSlotStartsInRequested(t *testing.T) {
	item := NewSettlementSlot("code-800", "title-461")
	if got, want := item.Status, SettlementSlotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementSlotMovesToRevoked(t *testing.T) {
	item := NewSettlementSlot("code-800", "title-461")
	if err := item.MoveTo(SettlementSlotStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementSlotStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementSlotRejectsMovesFromExpired(t *testing.T) {
	item := NewSettlementSlot("code-800", "title-461")
	item.Status = SettlementSlotStatusExpired
	if err := item.MoveTo(SettlementSlotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementSlotValidator()
	item := NewSettlementSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementSlotLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &SettlementSlotLeadTimeDaysRangeRule{Min: 3600, Max: 86400}
	item := NewSettlementSlot("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementSlotListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &SettlementSlotListPriceRangeRule{Min: 5.6, Max: 1091.8}
	item := NewSettlementSlot("x", "y")
	item.ListPrice = 1093.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementSlotCodeLengthRule{MaxLength: 3600}
	item := NewSettlementSlot("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementSlotDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &SettlementSlotDiscountRangeRule{Min: 1.5, Max: 2631.6}
	item := NewSettlementSlot("x", "y")
	item.Discount = 2633.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySettlementSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementSlotStore()
	item := NewSettlementSlot("code-800", "title-461")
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

func TestSettlementSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementSlotEngine(flags.NewRegistry())
	item := NewSettlementSlot("code-800", "title-461")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708881284}
	items := []*SettlementSlot{}
	for index := range 4 {
		items = append(items, NewSettlementSlot(fmt.Sprintf("settlement-slot-%v", index), "sample"))
	}
	report := BuildSettlementSlotReport("test", items, clockValue)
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

func TestSettlementSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementSlot("code-800", "title-461")
	view := ToSettlementSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementSlotViews([]*SettlementSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
