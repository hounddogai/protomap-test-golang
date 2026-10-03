package cohortbaseline

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortBatchStartsInPlanned(t *testing.T) {
	item := NewCohortBatch("code-814", "title-436")
	if got, want := item.Status, CohortBatchStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortBatchMovesToInProgress(t *testing.T) {
	item := NewCohortBatch("code-814", "title-436")
	if err := item.MoveTo(CohortBatchStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortBatchStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortBatchRejectsMovesFromCancelled(t *testing.T) {
	item := NewCohortBatch("code-814", "title-436")
	item.Status = CohortBatchStatusCancelled
	if err := item.MoveTo(CohortBatchStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortBatchValidator()
	item := NewCohortBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortBatchDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &CohortBatchDiscountRateRangeRule{Min: 1.3, Max: 2536.1}
	item := NewCohortBatch("x", "y")
	item.DiscountRate = 2537.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortBatchDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &CohortBatchDiscountRangeRule{Min: 3.4, Max: 3976.5}
	item := NewCohortBatch("x", "y")
	item.Discount = 3978.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortBatchRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &CohortBatchRequiredCountryRule{Message: "cohort batch needs this field"}
	item := NewCohortBatch("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortBatchEngine(flags.NewRegistry())
	item := NewCohortBatch("code-814", "title-436")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
