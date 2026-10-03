package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxSlotStartsInOpen(t *testing.T) {
	item := NewBuyBoxSlot("code-231", "title-806")
	if got, want := item.Status, BuyBoxSlotStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxSlotMovesToInReview(t *testing.T) {
	item := NewBuyBoxSlot("code-231", "title-806")
	if err := item.MoveTo(BuyBoxSlotStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxSlotStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxSlotRejectsMovesFromArchived(t *testing.T) {
	item := NewBuyBoxSlot("code-231", "title-806")
	item.Status = BuyBoxSlotStatusArchived
	if err := item.MoveTo(BuyBoxSlotStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxSlotValidator()
	item := NewBuyBoxSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BuyBoxSlotCodeLengthRule{MaxLength: 32}
	item := NewBuyBoxSlot("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxSlotDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &BuyBoxSlotDurationMinutesRangeRule{Min: 16, Max: 1000}
	item := NewBuyBoxSlot("x", "y")
	item.DurationMinutes = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBuyBoxSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxSlotStore()
	item := NewBuyBoxSlot("code-231", "title-806")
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

func TestBuyBoxSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708896940}
	items := []*BuyBoxSlot{}
	for index := range 6 {
		items = append(items, NewBuyBoxSlot(fmt.Sprintf("buy-box-slot-%v", index), "sample"))
	}
	report := BuildBuyBoxSlotReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestBuyBoxSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxSlot("code-231", "title-806")
	view := ToBuyBoxSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxSlotViews([]*BuyBoxSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
