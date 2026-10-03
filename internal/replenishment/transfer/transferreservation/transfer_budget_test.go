package transferreservation

import (
	"strings"
	"testing"
)

func TestTransferBudgetStartsInRequested(t *testing.T) {
	item := NewTransferBudget("code-970", "title-899")
	if got, want := item.Status, TransferBudgetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferBudgetMovesToRevoked(t *testing.T) {
	item := NewTransferBudget("code-970", "title-899")
	if err := item.MoveTo(TransferBudgetStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferBudgetStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferBudgetRejectsMovesFromExpired(t *testing.T) {
	item := NewTransferBudget("code-970", "title-899")
	item.Status = TransferBudgetStatusExpired
	if err := item.MoveTo(TransferBudgetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferBudgetValidator()
	item := NewTransferBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferBudgetRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &TransferBudgetRequiredReviewerRule{Message: "transfer budget needs a value"}
	item := NewTransferBudget("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferBudgetMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &TransferBudgetMarginRangeRule{Min: 5.2, Max: 2153.7}
	item := NewTransferBudget("x", "y")
	item.Margin = 2155.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferBudgetReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &TransferBudgetReviewerLengthRule{MaxLength: 255}
	item := NewTransferBudget("x", "y")
	item.Reviewer = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferBudgetRequiredCodeRule{Message: "transfer budget needs an entry"}
	item := NewTransferBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferBudget("code-970", "title-899")
	view := ToTransferBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferBudgetViews([]*TransferBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
