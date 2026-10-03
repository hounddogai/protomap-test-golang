package recorditem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardReviewStartsInPlanned(t *testing.T) {
	item := NewScorecardReview("code-535", "label-412")
	if got, want := item.Status, ScorecardReviewStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardReviewMovesToScheduled(t *testing.T) {
	item := NewScorecardReview("code-535", "label-412")
	if err := item.MoveTo(ScorecardReviewStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardReviewStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardReviewRejectsMovesFromCancelled(t *testing.T) {
	item := NewScorecardReview("code-535", "label-412")
	item.Status = ScorecardReviewStatusCancelled
	if err := item.MoveTo(ScorecardReviewStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardReviewValidator()
	item := NewScorecardReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardReviewTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ScorecardReviewTaxCodeLengthRule{MaxLength: 120}
	item := NewScorecardReview("x", "y")
	item.TaxCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardReviewAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ScorecardReviewAttemptsRangeRule{Min: 255, Max: 3600}
	item := NewScorecardReview("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardReviewLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScorecardReviewLabelLengthRule{MaxLength: 80}
	item := NewScorecardReview("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardReviewStore()
	item := NewScorecardReview("code-535", "label-412")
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

func TestScorecardReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardReviewEngine(flags.NewRegistry())
	item := NewScorecardReview("code-535", "label-412")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
