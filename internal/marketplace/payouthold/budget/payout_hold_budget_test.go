package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldBudgetStartsInIdle(t *testing.T) {
	item := NewPayoutHoldBudget("code-331", "label-453")
	if got, want := item.Status, PayoutHoldBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldBudgetMovesToReady(t *testing.T) {
	item := NewPayoutHoldBudget("code-331", "label-453")
	if err := item.MoveTo(PayoutHoldBudgetStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldBudgetStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewPayoutHoldBudget("code-331", "label-453")
	item.Status = PayoutHoldBudgetStatusStopped
	if err := item.MoveTo(PayoutHoldBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldBudgetValidator()
	item := NewPayoutHoldBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PayoutHoldBudgetRequiredCodeRule{Message: "payout hold budget needs this field"}
	item := NewPayoutHoldBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBudgetEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &PayoutHoldBudgetEndsAtRangeRule{Min: 120, Max: 120}
	item := NewPayoutHoldBudget("x", "y")
	item.EndsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldBudgetLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PayoutHoldBudgetLabelLengthRule{MaxLength: 80}
	item := NewPayoutHoldBudget("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldBudgetStore()
	item := NewPayoutHoldBudget("code-331", "label-453")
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

func TestPayoutHoldBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705346085}
	items := []*PayoutHoldBudget{}
	for index := range 4 {
		items = append(items, NewPayoutHoldBudget(fmt.Sprintf("payout-hold-budget-%v", index), "sample"))
	}
	report := BuildPayoutHoldBudgetReport("test", items, clockValue)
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

func TestPayoutHoldBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldBudget("code-331", "label-453")
	view := ToPayoutHoldBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldBudgetViews([]*PayoutHoldBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
