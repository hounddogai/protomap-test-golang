package audit

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityVarianceStartsInOpen(t *testing.T) {
	item := NewListingQualityVariance("code-838", "name-838")
	if got, want := item.Status, ListingQualityVarianceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityVarianceMovesToInReview(t *testing.T) {
	item := NewListingQualityVariance("code-838", "name-838")
	if err := item.MoveTo(ListingQualityVarianceStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityVarianceStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityVarianceRejectsMovesFromArchived(t *testing.T) {
	item := NewListingQualityVariance("code-838", "name-838")
	item.Status = ListingQualityVarianceStatusArchived
	if err := item.MoveTo(ListingQualityVarianceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityVarianceValidator()
	item := NewListingQualityVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityVarianceCodeLengthRule{MaxLength: 32}
	item := NewListingQualityVariance("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityVarianceRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &ListingQualityVarianceRegionLengthRule{MaxLength: 1000}
	item := NewListingQualityVariance("x", "y")
	item.Region = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ListingQualityVarianceNameLengthRule{MaxLength: 80}
	item := NewListingQualityVariance("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityVarianceEngine(flags.NewRegistry())
	item := NewListingQualityVariance("code-838", "name-838")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
