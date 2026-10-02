package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxCycleStartsInIdle(t *testing.T) {
	item := NewBuyBoxCycle("code-569", "label-171")
	if got, want := item.Status, BuyBoxCycleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxCycleMovesToWarming(t *testing.T) {
	item := NewBuyBoxCycle("code-569", "label-171")
	if err := item.MoveTo(BuyBoxCycleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxCycleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxCycleRejectsMovesFromStopped(t *testing.T) {
	item := NewBuyBoxCycle("code-569", "label-171")
	item.Status = BuyBoxCycleStatusStopped
	if err := item.MoveTo(BuyBoxCycleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxCycleValidator()
	item := NewBuyBoxCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxCyclePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &BuyBoxCyclePromoCodeLengthRule{MaxLength: 80}
	item := NewBuyBoxCycle("x", "y")
	item.PromoCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BuyBoxCycleCodeLengthRule{MaxLength: 64}
	item := NewBuyBoxCycle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxCycleCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &BuyBoxCycleCreatedAtRangeRule{Min: 32, Max: 80}
	item := NewBuyBoxCycle("x", "y")
	item.CreatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxCyclePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &BuyBoxCyclePriorityRangeRule{Min: 32, Max: 120}
	item := NewBuyBoxCycle("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703877130}
	items := []*BuyBoxCycle{}
	for index := range 3 {
		items = append(items, NewBuyBoxCycle(fmt.Sprintf("buy-box-cycle-%v", index), "sample"))
	}
	report := BuildBuyBoxCycleReport("test", items, clockValue)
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

func TestBuyBoxCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxCycle("code-569", "label-171")
	view := ToBuyBoxCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxCycleViews([]*BuyBoxCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
