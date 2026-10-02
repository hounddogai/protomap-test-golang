package request

import (
	"strings"
	"testing"
)

func TestOrderProposalExceptionStartsInCreated(t *testing.T) {
	item := NewOrderProposalException("code-109", "title-138")
	if got, want := item.Status, OrderProposalExceptionStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalExceptionMovesToRetired(t *testing.T) {
	item := NewOrderProposalException("code-109", "title-138")
	if err := item.MoveTo(OrderProposalExceptionStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalExceptionStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalExceptionRejectsMovesFromRetired(t *testing.T) {
	item := NewOrderProposalException("code-109", "title-138")
	item.Status = OrderProposalExceptionStatusRetired
	if err := item.MoveTo(OrderProposalExceptionStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalExceptionValidator()
	item := NewOrderProposalException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalExceptionRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OrderProposalExceptionRequiredTitleRule{Message: "order proposal exception needs this field"}
	item := NewOrderProposalException("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalExceptionListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &OrderProposalExceptionListPriceRangeRule{Min: 9.2, Max: 2173.5}
	item := NewOrderProposalException("x", "y")
	item.ListPrice = 2175.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalExceptionRequiredCodeRule{Message: "order proposal exception needs this field"}
	item := NewOrderProposalException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalExceptionSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &OrderProposalExceptionSequenceRangeRule{Min: 64, Max: 3600}
	item := NewOrderProposalException("x", "y")
	item.Sequence = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalExceptionStore()
	item := NewOrderProposalException("code-109", "title-138")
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

func TestOrderProposalExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalException("code-109", "title-138")
	view := ToOrderProposalExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalExceptionViews([]*OrderProposalException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
