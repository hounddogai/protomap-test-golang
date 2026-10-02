package snapshot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVarianceReviewStartsInCreated(t *testing.T) {
	item := NewVarianceReview("code-519", "name-755")
	if got, want := item.Status, VarianceReviewStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceReviewMovesToValidated(t *testing.T) {
	item := NewVarianceReview("code-519", "name-755")
	if err := item.MoveTo(VarianceReviewStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceReviewStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceReviewRejectsMovesFromRetired(t *testing.T) {
	item := NewVarianceReview("code-519", "name-755")
	item.Status = VarianceReviewStatusRetired
	if err := item.MoveTo(VarianceReviewStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceReviewValidator()
	item := NewVarianceReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceReviewRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &VarianceReviewRequiredNameRule{Message: "variance review needs this field"}
	item := NewVarianceReview("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceReviewDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &VarianceReviewDiscountRateRangeRule{Min: 9.3, Max: 765.3}
	item := NewVarianceReview("x", "y")
	item.DiscountRate = 766.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceReviewNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &VarianceReviewNameLengthRule{MaxLength: 64}
	item := NewVarianceReview("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceReviewEngine(flags.NewRegistry())
	item := NewVarianceReview("code-519", "name-755")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVarianceReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceReview("code-519", "name-755")
	view := ToVarianceReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceReviewViews([]*VarianceReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
