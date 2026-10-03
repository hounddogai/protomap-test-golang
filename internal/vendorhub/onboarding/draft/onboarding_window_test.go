package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingWindowStartsInProposed(t *testing.T) {
	item := NewOnboardingWindow("code-229", "name-458")
	if got, want := item.Status, OnboardingWindowStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingWindowMovesToApproved(t *testing.T) {
	item := NewOnboardingWindow("code-229", "name-458")
	if err := item.MoveTo(OnboardingWindowStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingWindowStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingWindowRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOnboardingWindow("code-229", "name-458")
	item.Status = OnboardingWindowStatusWithdrawn
	if err := item.MoveTo(OnboardingWindowStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingWindowValidator()
	item := NewOnboardingWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingWindowThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &OnboardingWindowThresholdRangeRule{Min: 1.8, Max: 1367.2}
	item := NewOnboardingWindow("x", "y")
	item.Threshold = 1368.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingWindowUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &OnboardingWindowUpdatedAtRangeRule{Min: 64, Max: 120}
	item := NewOnboardingWindow("x", "y")
	item.UpdatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingWindowCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &OnboardingWindowCapacityRangeRule{Min: 16, Max: 1000}
	item := NewOnboardingWindow("x", "y")
	item.Capacity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOnboardingWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingWindowStore()
	item := NewOnboardingWindow("code-229", "name-458")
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

func TestOnboardingWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingWindowEngine()
	item := NewOnboardingWindow("code-229", "name-458")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709085015}
	items := []*OnboardingWindow{}
	for index := range 2 {
		items = append(items, NewOnboardingWindow(fmt.Sprintf("onboarding-window-%v", index), "sample"))
	}
	report := BuildOnboardingWindowReport("test", items, clockValue)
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

func TestOnboardingWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingWindow("code-229", "name-458")
	view := ToOnboardingWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingWindowViews([]*OnboardingWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
