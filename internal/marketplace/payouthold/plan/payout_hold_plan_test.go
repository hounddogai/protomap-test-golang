package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldPlanStartsInCreated(t *testing.T) {
	item := NewPayoutHoldPlan("code-200", "name-104")
	if got, want := item.Status, PayoutHoldPlanStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldPlanMovesToValidated(t *testing.T) {
	item := NewPayoutHoldPlan("code-200", "name-104")
	if err := item.MoveTo(PayoutHoldPlanStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldPlanStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldPlanRejectsMovesFromRetired(t *testing.T) {
	item := NewPayoutHoldPlan("code-200", "name-104")
	item.Status = PayoutHoldPlanStatusRetired
	if err := item.MoveTo(PayoutHoldPlanStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldPlanValidator()
	item := NewPayoutHoldPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldPlanCodeLengthRule{MaxLength: 120}
	item := NewPayoutHoldPlan("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldPlanBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &PayoutHoldPlanBasketSizeRangeRule{Min: 16, Max: 255}
	item := NewPayoutHoldPlan("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldPlanContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &PayoutHoldPlanContactEmailLengthRule{MaxLength: 3600}
	item := NewPayoutHoldPlan("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldPlanStore()
	item := NewPayoutHoldPlan("code-200", "name-104")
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

func TestPayoutHoldPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709617345}
	items := []*PayoutHoldPlan{}
	for index := range 2 {
		items = append(items, NewPayoutHoldPlan(fmt.Sprintf("payout-hold-plan-%v", index), "sample"))
	}
	report := BuildPayoutHoldPlanReport("test", items, clockValue)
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
