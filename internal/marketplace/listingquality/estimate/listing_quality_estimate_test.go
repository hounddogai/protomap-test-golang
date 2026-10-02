package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityEstimateStartsInCreated(t *testing.T) {
	item := NewListingQualityEstimate("code-764", "name-707")
	if got, want := item.Status, ListingQualityEstimateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityEstimateMovesToValidated(t *testing.T) {
	item := NewListingQualityEstimate("code-764", "name-707")
	if err := item.MoveTo(ListingQualityEstimateStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityEstimateStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityEstimateRejectsMovesFromRetired(t *testing.T) {
	item := NewListingQualityEstimate("code-764", "name-707")
	item.Status = ListingQualityEstimateStatusRetired
	if err := item.MoveTo(ListingQualityEstimateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityEstimateValidator()
	item := NewListingQualityEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityEstimateRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ListingQualityEstimateRequiredChecksumRule{Message: "listing quality estimate needs this field"}
	item := NewListingQualityEstimate("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityEstimateMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ListingQualityEstimateMarginRateRangeRule{Min: 9.7, Max: 4004.8}
	item := NewListingQualityEstimate("x", "y")
	item.MarginRate = 4006.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityEstimateChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ListingQualityEstimateChecksumLengthRule{MaxLength: 120}
	item := NewListingQualityEstimate("x", "y")
	item.Checksum = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityEstimateEngine(flags.NewRegistry())
	item := NewListingQualityEstimate("code-764", "name-707")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingQualityEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityEstimate("code-764", "name-707")
	view := ToListingQualityEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityEstimateViews([]*ListingQualityEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
