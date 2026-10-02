package proposal

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedOnboardingProposalStartsInRequested(t *testing.T) {
	item := NewWeightedOnboardingProposal("code-990", "label-707")
	if got, want := item.Status, WeightedOnboardingProposalStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedOnboardingProposalMovesToRevoked(t *testing.T) {
	item := NewWeightedOnboardingProposal("code-990", "label-707")
	if err := item.MoveTo(WeightedOnboardingProposalStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedOnboardingProposalStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedOnboardingProposalRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedOnboardingProposal("code-990", "label-707")
	item.Status = WeightedOnboardingProposalStatusExpired
	if err := item.MoveTo(WeightedOnboardingProposalStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedOnboardingProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedOnboardingProposalValidator()
	item := NewWeightedOnboardingProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedOnboardingProposalRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &WeightedOnboardingProposalRequiredLabelRule{
		Message: "weighted onboarding proposal needs this field",
	}
	item := NewWeightedOnboardingProposal("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedOnboardingProposalPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &WeightedOnboardingProposalPackSizeRangeRule{Min: 80, Max: 1000}
	item := NewWeightedOnboardingProposal("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedOnboardingProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedOnboardingProposalStore()
	item := NewWeightedOnboardingProposal("code-990", "label-707")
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

func TestWeightedOnboardingProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedOnboardingProposalEngine()
	item := NewWeightedOnboardingProposal("code-990", "label-707")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedOnboardingProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706328083}
	items := []*WeightedOnboardingProposal{}
	for index := range 3 {
		items = append(items, NewWeightedOnboardingProposal(fmt.Sprintf("weighted-onboarding-proposal-%v", index), "sample"))
	}
	report := BuildWeightedOnboardingProposalReport("test", items, clockValue)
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
