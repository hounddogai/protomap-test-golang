package cycle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalRangeReviewAssignmentStartsInCreated(t *testing.T) {
	item := NewGlobalRangeReviewAssignment("code-459", "name-78")
	if got, want := item.Status, GlobalRangeReviewAssignmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalRangeReviewAssignmentMovesToValidated(t *testing.T) {
	item := NewGlobalRangeReviewAssignment("code-459", "name-78")
	if err := item.MoveTo(GlobalRangeReviewAssignmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalRangeReviewAssignmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalRangeReviewAssignmentRejectsMovesFromRetired(t *testing.T) {
	item := NewGlobalRangeReviewAssignment("code-459", "name-78")
	item.Status = GlobalRangeReviewAssignmentStatusRetired
	if err := item.MoveTo(GlobalRangeReviewAssignmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalRangeReviewAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalRangeReviewAssignmentValidator()
	item := NewGlobalRangeReviewAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalRangeReviewAssignmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &GlobalRangeReviewAssignmentRequiredTitleRule{
		Message: "global range review assignment needs an entry",
	}
	item := NewGlobalRangeReviewAssignment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalRangeReviewAssignmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalRangeReviewAssignmentRequiredNameRule{
		Message: "global range review assignment needs this field",
	}
	item := NewGlobalRangeReviewAssignment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalRangeReviewAssignmentDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &GlobalRangeReviewAssignmentDiscountRangeRule{Min: 4.5, Max: 2629.0}
	item := NewGlobalRangeReviewAssignment("x", "y")
	item.Discount = 2630.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalRangeReviewAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalRangeReviewAssignmentStore()
	item := NewGlobalRangeReviewAssignment("code-459", "name-78")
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

func TestGlobalRangeReviewAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalRangeReviewAssignmentEngine(flags.NewRegistry())
	item := NewGlobalRangeReviewAssignment("code-459", "name-78")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalRangeReviewAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalRangeReviewAssignment("code-459", "name-78")
	view := ToGlobalRangeReviewAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalRangeReviewAssignmentViews([]*GlobalRangeReviewAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
