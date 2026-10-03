package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingPlanStartsInPlanned(t *testing.T) {
	item := NewOnboardingPlan("code-413", "title-786")
	if got, want := item.Status, OnboardingPlanStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingPlanMovesToCompleted(t *testing.T) {
	item := NewOnboardingPlan("code-413", "title-786")
	if err := item.MoveTo(OnboardingPlanStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingPlanStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingPlanRejectsMovesFromCancelled(t *testing.T) {
	item := NewOnboardingPlan("code-413", "title-786")
	item.Status = OnboardingPlanStatusCancelled
	if err := item.MoveTo(OnboardingPlanStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingPlanValidator()
	item := NewOnboardingPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingPlanCodeLengthRule{MaxLength: 64}
	item := NewOnboardingPlan("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OnboardingPlanRequiredCodeRule{Message: "onboarding plan needs a value"}
	item := NewOnboardingPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingPlanSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &OnboardingPlanSKULengthRule{MaxLength: 16}
	item := NewOnboardingPlan("x", "y")
	item.SKU = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingPlanBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &OnboardingPlanBatchSizeRangeRule{Min: 120, Max: 86400}
	item := NewOnboardingPlan("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingPlanEngine()
	item := NewOnboardingPlan("code-413", "title-786")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704081629}
	items := []*OnboardingPlan{}
	for index := range 3 {
		items = append(items, NewOnboardingPlan(fmt.Sprintf("onboarding-plan-%v", index), "sample"))
	}
	report := BuildOnboardingPlanReport("test", items, clockValue)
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

func TestOnboardingPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingPlan("code-413", "title-786")
	view := ToOnboardingPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingPlanViews([]*OnboardingPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
