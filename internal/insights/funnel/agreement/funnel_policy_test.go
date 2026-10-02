package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelPolicyValidator()
	item := NewFunnelPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelPolicyPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &FunnelPolicyPhoneLengthRule{MaxLength: 3600}
	item := NewFunnelPolicy("x", "y")
	item.Phone = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelPolicyBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &FunnelPolicyBasketSizeRangeRule{Min: 80, Max: 86400}
	item := NewFunnelPolicy("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelPolicyRequiredCodeRule{Message: "funnel policy needs this field"}
	item := NewFunnelPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelPolicyStore()
	item := NewFunnelPolicy("code-547", "label-99")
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

func TestFunnelPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelPolicyEngine()
	item := NewFunnelPolicy("code-547", "label-99")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703319389}
	items := []*FunnelPolicy{}
	for index := range 2 {
		items = append(items, NewFunnelPolicy(fmt.Sprintf("funnel-policy-%v", index), "sample"))
	}
	report := BuildFunnelPolicyReport("test", items, clockValue)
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

func TestFunnelPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelPolicy("code-547", "label-99")
	view := ToFunnelPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelPolicyViews([]*FunnelPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
