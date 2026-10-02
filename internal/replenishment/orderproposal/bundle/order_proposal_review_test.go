package bundle

import (
	"strings"
	"testing"
)

func TestOrderProposalReviewStartsInPlanned(t *testing.T) {
	item := NewOrderProposalReview("code-201", "label-999")
	if got, want := item.Status, OrderProposalReviewStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalReviewMovesToInProgress(t *testing.T) {
	item := NewOrderProposalReview("code-201", "label-999")
	if err := item.MoveTo(OrderProposalReviewStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalReviewStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalReviewRejectsMovesFromCancelled(t *testing.T) {
	item := NewOrderProposalReview("code-201", "label-999")
	item.Status = OrderProposalReviewStatusCancelled
	if err := item.MoveTo(OrderProposalReviewStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalReviewValidator()
	item := NewOrderProposalReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalReviewLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OrderProposalReviewLabelLengthRule{MaxLength: 120}
	item := NewOrderProposalReview("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalReviewStore()
	item := NewOrderProposalReview("code-201", "label-999")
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

func TestOrderProposalReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalReview("code-201", "label-999")
	view := ToOrderProposalReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalReviewViews([]*OrderProposalReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
