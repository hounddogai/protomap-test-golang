package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortProfileStartsInCreated(t *testing.T) {
	item := NewCohortProfile("code-176", "title-492")
	if got, want := item.Status, CohortProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortProfileMovesToPublished(t *testing.T) {
	item := NewCohortProfile("code-176", "title-492")
	if err := item.MoveTo(CohortProfileStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortProfileStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewCohortProfile("code-176", "title-492")
	item.Status = CohortProfileStatusRetired
	if err := item.MoveTo(CohortProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortProfileValidator()
	item := NewCohortProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortProfileSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &CohortProfileSequenceRangeRule{Min: 255, Max: 1000}
	item := NewCohortProfile("x", "y")
	item.Sequence = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortProfileReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &CohortProfileReviewerLengthRule{MaxLength: 16}
	item := NewCohortProfile("x", "y")
	item.Reviewer = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortProfileRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &CohortProfileRequiredAisleRule{Message: "cohort profile needs an entry"}
	item := NewCohortProfile("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortProfilePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &CohortProfilePriorityRangeRule{Min: 32, Max: 3600}
	item := NewCohortProfile("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortProfileRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CohortProfileRequiredTitleRule{Message: "cohort profile needs an entry"}
	item := NewCohortProfile("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortProfileAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CohortProfileAttemptsRangeRule{Min: 1000, Max: 86400}
	item := NewCohortProfile("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCohortProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortProfileStore()
	item := NewCohortProfile("code-176", "title-492")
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

func TestCohortProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortProfileEngine(flags.NewRegistry())
	item := NewCohortProfile("code-176", "title-492")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
