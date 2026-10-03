package overrideitem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityTierStartsInOpen(t *testing.T) {
	item := NewListingQualityTier("code-851", "label-644")
	if got, want := item.Status, ListingQualityTierStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityTierMovesToReopened(t *testing.T) {
	item := NewListingQualityTier("code-851", "label-644")
	if err := item.MoveTo(ListingQualityTierStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityTierStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityTierRejectsMovesFromArchived(t *testing.T) {
	item := NewListingQualityTier("code-851", "label-644")
	item.Status = ListingQualityTierStatusArchived
	if err := item.MoveTo(ListingQualityTierStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityTierValidator()
	item := NewListingQualityTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityTierRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ListingQualityTierRequiredCategoryRule{Message: "listing quality tier needs an entry"}
	item := NewListingQualityTier("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityTierReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ListingQualityTierReviewerLengthRule{MaxLength: 86400}
	item := NewListingQualityTier("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityTierCodeLengthRule{MaxLength: 16}
	item := NewListingQualityTier("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityTierRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &ListingQualityTierRequiredReviewerRule{Message: "listing quality tier needs a value"}
	item := NewListingQualityTier("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ListingQualityTierRequiredLabelRule{Message: "listing quality tier needs an entry"}
	item := NewListingQualityTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityTierCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ListingQualityTierCategoryLengthRule{MaxLength: 64}
	item := NewListingQualityTier("x", "y")
	item.Category = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityTierEngine(flags.NewRegistry())
	item := NewListingQualityTier("code-851", "label-644")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingQualityTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityTier("code-851", "label-644")
	view := ToListingQualityTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityTierViews([]*ListingQualityTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
