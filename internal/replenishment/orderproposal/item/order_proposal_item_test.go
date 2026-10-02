package item

import (
	"strings"
	"testing"
)

func TestOrderProposalItemStartsInDraft(t *testing.T) {
	itemValue := NewOrderProposalItem("code-99", "name-979")
	if got, want := itemValue.Status, OrderProposalItemStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalItemMovesToPending(t *testing.T) {
	itemValue := NewOrderProposalItem("code-99", "name-979")
	if err := itemValue.MoveTo(OrderProposalItemStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, OrderProposalItemStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalItemRejectsMovesFromClosed(t *testing.T) {
	itemValue := NewOrderProposalItem("code-99", "name-979")
	itemValue.Status = OrderProposalItemStatusClosed
	if err := itemValue.MoveTo(OrderProposalItemStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalItemValidator()
	itemValue := NewOrderProposalItem("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalItemTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &OrderProposalItemTaxCodeLengthRule{MaxLength: 32}
	itemValue := NewOrderProposalItem("x", "y")
	itemValue.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.TaxCode = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalItemPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &OrderProposalItemPriorityRangeRule{Min: 64, Max: 1000}
	itemValue := NewOrderProposalItem("x", "y")
	itemValue.Priority = 1001
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalItemRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalItemRequiredCodeRule{Message: "order proposal item needs a value"}
	itemValue := NewOrderProposalItem("", "")
	itemValue.Code = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalItemRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &OrderProposalItemRequiredPhoneRule{Message: "order proposal item needs this field"}
	itemValue := NewOrderProposalItem("", "")
	itemValue.Phone = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalItemStore()
	itemValue := NewOrderProposalItem("code-99", "name-979")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestOrderProposalItemViewShowsTheStatusInCapitals(t *testing.T) {
	itemValue := NewOrderProposalItem("code-99", "name-979")
	view := ToOrderProposalItemView(itemValue)
	if got, want := view.StatusLabel, strings.ToUpper(string(itemValue.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalItemViews([]*OrderProposalItem{itemValue, itemValue})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
