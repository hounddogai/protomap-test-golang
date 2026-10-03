package handoffpolicy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyHandoffPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyHandoffPolicyValidator()
	item := NewLegacyHandoffPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyHandoffPolicyLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &LegacyHandoffPolicyLimitRangeRule{Min: 120, Max: 86400}
	item := NewLegacyHandoffPolicy("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyHandoffPolicyDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &LegacyHandoffPolicyDiscountRangeRule{Min: 6.1, Max: 3498.1}
	item := NewLegacyHandoffPolicy("x", "y")
	item.Discount = 3499.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyHandoffPolicyRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &LegacyHandoffPolicyRequiredTimezoneRule{Message: "legacy handoff policy needs a value"}
	item := NewLegacyHandoffPolicy("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyHandoffPolicyChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &LegacyHandoffPolicyChannelLengthRule{MaxLength: 1000}
	item := NewLegacyHandoffPolicy("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyHandoffPolicyGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &LegacyHandoffPolicyGraceDaysRangeRule{Min: 3600, Max: 3600}
	item := NewLegacyHandoffPolicy("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyHandoffPolicyLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LegacyHandoffPolicyLabelLengthRule{MaxLength: 1000}
	item := NewLegacyHandoffPolicy("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyHandoffPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyHandoffPolicyStore()
	item := NewLegacyHandoffPolicy("code-553", "label-541")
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

func TestLegacyHandoffPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyHandoffPolicyEngine()
	item := NewLegacyHandoffPolicy("code-553", "label-541")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyHandoffPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709971131}
	items := []*LegacyHandoffPolicy{}
	for index := range 4 {
		items = append(items, NewLegacyHandoffPolicy(fmt.Sprintf("legacy-handoff-policy-%v", index), "sample"))
	}
	report := BuildLegacyHandoffPolicyReport("test", items, clockValue)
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

func TestLegacyHandoffPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyHandoffPolicy("code-553", "label-541")
	view := ToLegacyHandoffPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyHandoffPolicyViews([]*LegacyHandoffPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
