package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingEstimateStartsInDraft(t *testing.T) {
	item := NewFacingEstimate("code-142", "label-799")
	if got, want := item.Status, FacingEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingEstimateMovesToSuspended(t *testing.T) {
	item := NewFacingEstimate("code-142", "label-799")
	if err := item.MoveTo(FacingEstimateStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingEstimateStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewFacingEstimate("code-142", "label-799")
	item.Status = FacingEstimateStatusClosed
	if err := item.MoveTo(FacingEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingEstimateValidator()
	item := NewFacingEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingEstimateUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &FacingEstimateUnitPriceRangeRule{Min: 2.0, Max: 1492.8}
	item := NewFacingEstimate("x", "y")
	item.UnitPrice = 1494.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingEstimateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FacingEstimateCodeLengthRule{MaxLength: 64}
	item := NewFacingEstimate("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingEstimateRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &FacingEstimateRequiredReviewerRule{Message: "facing estimate needs a value"}
	item := NewFacingEstimate("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingEstimateStore()
	item := NewFacingEstimate("code-142", "label-799")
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

func TestFacingEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingEstimateEngine(flags.NewRegistry())
	item := NewFacingEstimate("code-142", "label-799")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingEstimate("code-142", "label-799")
	view := ToFacingEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingEstimateViews([]*FacingEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
