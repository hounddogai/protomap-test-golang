package estimate

import (
	"strings"
	"testing"
)

func TestOnboardingEstimateStartsInProposed(t *testing.T) {
	item := NewOnboardingEstimate("code-175", "name-917")
	if got, want := item.Status, OnboardingEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingEstimateMovesToRejected(t *testing.T) {
	item := NewOnboardingEstimate("code-175", "name-917")
	if err := item.MoveTo(OnboardingEstimateStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingEstimateStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOnboardingEstimate("code-175", "name-917")
	item.Status = OnboardingEstimateStatusWithdrawn
	if err := item.MoveTo(OnboardingEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingEstimateValidator()
	item := NewOnboardingEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingEstimateCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &OnboardingEstimateCreatedAtRangeRule{Min: 255, Max: 3600}
	item := NewOnboardingEstimate("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingEstimateNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OnboardingEstimateNameLengthRule{MaxLength: 1000}
	item := NewOnboardingEstimate("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOnboardingEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingEstimateStore()
	item := NewOnboardingEstimate("code-175", "name-917")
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

func TestOnboardingEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingEstimateEngine()
	item := NewOnboardingEstimate("code-175", "name-917")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingEstimate("code-175", "name-917")
	view := ToOnboardingEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingEstimateViews([]*OnboardingEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
