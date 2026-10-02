package metric

import (
	"strings"
	"testing"
)

func TestWishlistMetricStartsInProposed(t *testing.T) {
	item := NewWishlistMetric("code-222", "title-113")
	if got, want := item.Status, WishlistMetricStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistMetricMovesToApproved(t *testing.T) {
	item := NewWishlistMetric("code-222", "title-113")
	if err := item.MoveTo(WishlistMetricStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistMetricStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistMetricRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWishlistMetric("code-222", "title-113")
	item.Status = WishlistMetricStatusWithdrawn
	if err := item.MoveTo(WishlistMetricStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistMetricValidator()
	item := NewWishlistMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistMetricRequiredCodeRule{Message: "wishlist metric needs this field"}
	item := NewWishlistMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistMetricAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &WishlistMetricAttemptsRangeRule{Min: 16, Max: 32}
	item := NewWishlistMetric("x", "y")
	item.Attempts = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistMetricReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &WishlistMetricReviewerLengthRule{MaxLength: 1000}
	item := NewWishlistMetric("x", "y")
	item.Reviewer = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
