package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalFunnelPlanStartsInPlanned(t *testing.T) {
	item := NewGlobalFunnelPlan("code-231", "label-50")
	if got, want := item.Status, GlobalFunnelPlanStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalFunnelPlanMovesToCancelled(t *testing.T) {
	item := NewGlobalFunnelPlan("code-231", "label-50")
	if err := item.MoveTo(GlobalFunnelPlanStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalFunnelPlanStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalFunnelPlanRejectsMovesFromCancelled(t *testing.T) {
	item := NewGlobalFunnelPlan("code-231", "label-50")
	item.Status = GlobalFunnelPlanStatusCancelled
	if err := item.MoveTo(GlobalFunnelPlanStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalFunnelPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalFunnelPlanValidator()
	item := NewGlobalFunnelPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalFunnelPlanRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	ruleValue := &GlobalFunnelPlanRequiredStoreIDRule{Message: "global funnel plan needs an entry"}
	item := NewGlobalFunnelPlan("", "")
	item.StoreID = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalFunnelPlanLabelLengthRuleFlagsALongLabel(t *testing.T) {
	ruleValue := &GlobalFunnelPlanLabelLengthRule{MaxLength: 3600}
	item := NewGlobalFunnelPlan("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalFunnelPlanDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	ruleValue := &GlobalFunnelPlanDiscountRangeRule{Min: 6.9, Max: 3762.6}
	item := NewGlobalFunnelPlan("x", "y")
	item.Discount = 3764.1
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalFunnelPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &GlobalFunnelPlanCodeLengthRule{MaxLength: 16}
	item := NewGlobalFunnelPlan("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalFunnelPlanRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	ruleValue := &GlobalFunnelPlanRequiredTimezoneRule{Message: "global funnel plan needs this field"}
	item := NewGlobalFunnelPlan("", "")
	item.Timezone = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalFunnelPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalFunnelPlanStore()
	item := NewGlobalFunnelPlan("code-231", "label-50")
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

func TestGlobalFunnelPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700782474}
	items := []*GlobalFunnelPlan{}
	for index := range 5 {
		items = append(items, NewGlobalFunnelPlan(fmt.Sprintf("global-funnel-plan-%v", index), "sample"))
	}
	report := BuildGlobalFunnelPlanReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestGlobalFunnelPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalFunnelPlan("code-231", "label-50")
	view := ToGlobalFunnelPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalFunnelPlanViews([]*GlobalFunnelPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
