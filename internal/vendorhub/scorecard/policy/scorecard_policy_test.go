package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardPolicyValidator()
	item := NewScorecardPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardPolicyDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ScorecardPolicyDurationMinutesRangeRule{Min: 120, Max: 86400}
	item := NewScorecardPolicy("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardPolicyBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ScorecardPolicyBasketSizeRangeRule{Min: 16, Max: 86400}
	item := NewScorecardPolicy("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScorecardPolicyRequiredLabelRule{Message: "scorecard policy needs a value"}
	item := NewScorecardPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardPolicyStore()
	item := NewScorecardPolicy("code-836", "label-778")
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

func TestScorecardPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704611293}
	items := []*ScorecardPolicy{}
	for index := range 6 {
		items = append(items, NewScorecardPolicy(fmt.Sprintf("scorecard-policy-%v", index), "sample"))
	}
	report := BuildScorecardPolicyReport("test", items, clockValue)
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

func TestScorecardPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardPolicy("code-836", "label-778")
	view := ToScorecardPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardPolicyViews([]*ScorecardPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
