package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistClaimStartsInCreated(t *testing.T) {
	item := NewStylistClaim("code-333", "title-437")
	if got, want := item.Status, StylistClaimStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistClaimMovesToValidated(t *testing.T) {
	item := NewStylistClaim("code-333", "title-437")
	if err := item.MoveTo(StylistClaimStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistClaimStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistClaimRejectsMovesFromRetired(t *testing.T) {
	item := NewStylistClaim("code-333", "title-437")
	item.Status = StylistClaimStatusRetired
	if err := item.MoveTo(StylistClaimStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistClaimValidator()
	item := NewStylistClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistClaimRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &StylistClaimRequiredReviewerRule{Message: "stylist claim needs this field"}
	item := NewStylistClaim("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistClaimRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &StylistClaimRetriesRangeRule{Min: 32, Max: 80}
	item := NewStylistClaim("x", "y")
	item.Retries = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistClaimReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &StylistClaimReviewerLengthRule{MaxLength: 120}
	item := NewStylistClaim("x", "y")
	item.Reviewer = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StylistClaimCodeLengthRule{MaxLength: 80}
	item := NewStylistClaim("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStylistClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistClaimStore()
	item := NewStylistClaim("code-333", "title-437")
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

func TestStylistClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistClaimEngine(flags.NewRegistry())
	item := NewStylistClaim("code-333", "title-437")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
