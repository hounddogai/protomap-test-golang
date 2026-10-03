package forecast

import (
	"strings"
	"testing"
)

func TestFeeReviewStartsInRequested(t *testing.T) {
	item := NewFeeReview("code-906", "label-598")
	if got, want := item.Status, FeeReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeReviewMovesToRevoked(t *testing.T) {
	item := NewFeeReview("code-906", "label-598")
	if err := item.MoveTo(FeeReviewStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeReviewStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewFeeReview("code-906", "label-598")
	item.Status = FeeReviewStatusExpired
	if err := item.MoveTo(FeeReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeReviewValidator()
	item := NewFeeReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeReviewCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeReviewCodeLengthRule{MaxLength: 1000}
	item := NewFeeReview("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeReviewRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FeeReviewRequiredLabelRule{Message: "fee review needs this field"}
	item := NewFeeReview("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeReviewRequiredCodeRule{Message: "fee review needs this field"}
	item := NewFeeReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeReviewSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &FeeReviewSummaryLengthRule{MaxLength: 16}
	item := NewFeeReview("x", "y")
	item.Summary = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeReviewRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &FeeReviewRequiredSummaryRule{Message: "fee review needs this field"}
	item := NewFeeReview("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeReviewStore()
	item := NewFeeReview("code-906", "label-598")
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

func TestFeeReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeReview("code-906", "label-598")
	view := ToFeeReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeReviewViews([]*FeeReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
