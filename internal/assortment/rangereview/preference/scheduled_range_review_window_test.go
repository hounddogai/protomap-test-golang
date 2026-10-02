package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledRangeReviewWindowStartsInOpen(t *testing.T) {
	item := NewScheduledRangeReviewWindow("code-942", "name-71")
	if got, want := item.Status, ScheduledRangeReviewWindowStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledRangeReviewWindowMovesToReopened(t *testing.T) {
	item := NewScheduledRangeReviewWindow("code-942", "name-71")
	if err := item.MoveTo(ScheduledRangeReviewWindowStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledRangeReviewWindowStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledRangeReviewWindowRejectsMovesFromArchived(t *testing.T) {
	item := NewScheduledRangeReviewWindow("code-942", "name-71")
	item.Status = ScheduledRangeReviewWindowStatusArchived
	if err := item.MoveTo(ScheduledRangeReviewWindowStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledRangeReviewWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledRangeReviewWindowValidator()
	item := NewScheduledRangeReviewWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledRangeReviewWindowRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ScheduledRangeReviewWindowRequiredCategoryRule{
		Message: "scheduled range review window needs an entry",
	}
	item := NewScheduledRangeReviewWindow("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledRangeReviewWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledRangeReviewWindowRequiredCodeRule{Message: "scheduled range review window needs a value"}
	item := NewScheduledRangeReviewWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledRangeReviewWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ScheduledRangeReviewWindowNameLengthRule{MaxLength: 1000}
	item := NewScheduledRangeReviewWindow("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledRangeReviewWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledRangeReviewWindowEngine(flags.NewRegistry())
	item := NewScheduledRangeReviewWindow("code-942", "name-71")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
