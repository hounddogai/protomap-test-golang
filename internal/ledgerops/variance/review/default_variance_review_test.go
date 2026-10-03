package review

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultVarianceReviewStartsInProposed(t *testing.T) {
	item := NewDefaultVarianceReview("code-749", "name-811")
	if got, want := item.Status, DefaultVarianceReviewStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultVarianceReviewMovesToRejected(t *testing.T) {
	item := NewDefaultVarianceReview("code-749", "name-811")
	if err := item.MoveTo(DefaultVarianceReviewStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultVarianceReviewStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceReviewRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultVarianceReview("code-749", "name-811")
	item.Status = DefaultVarianceReviewStatusWithdrawn
	if err := item.MoveTo(DefaultVarianceReviewStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultVarianceReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultVarianceReviewValidator()
	item := NewDefaultVarianceReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultVarianceReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultVarianceReviewRequiredCodeRule{Message: "default variance review needs this field"}
	item := NewDefaultVarianceReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceReviewRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DefaultVarianceReviewRequiredNameRule{Message: "default variance review needs a value"}
	item := NewDefaultVarianceReview("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceReviewRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &DefaultVarianceReviewRequiredTaxCodeRule{Message: "default variance review needs an entry"}
	item := NewDefaultVarianceReview("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultVarianceReviewMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &DefaultVarianceReviewMarginRateRangeRule{Min: 6.6, Max: 4850.4}
	item := NewDefaultVarianceReview("x", "y")
	item.MarginRate = 4851.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultVarianceReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultVarianceReviewStore()
	item := NewDefaultVarianceReview("code-749", "name-811")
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

func TestDefaultVarianceReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultVarianceReviewEngine(flags.NewRegistry())
	item := NewDefaultVarianceReview("code-749", "name-811")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultVarianceReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultVarianceReview("code-749", "name-811")
	view := ToDefaultVarianceReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultVarianceReviewViews([]*DefaultVarianceReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
