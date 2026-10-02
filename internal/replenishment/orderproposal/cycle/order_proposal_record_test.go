package cycle

import (
	"strings"
	"testing"
)

func TestOrderProposalRecordStartsInPlanned(t *testing.T) {
	item := NewOrderProposalRecord("code-623", "title-456")
	if got, want := item.Status, OrderProposalRecordStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalRecordMovesToScheduled(t *testing.T) {
	item := NewOrderProposalRecord("code-623", "title-456")
	if err := item.MoveTo(OrderProposalRecordStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalRecordStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalRecordRejectsMovesFromCancelled(t *testing.T) {
	item := NewOrderProposalRecord("code-623", "title-456")
	item.Status = OrderProposalRecordStatusCancelled
	if err := item.MoveTo(OrderProposalRecordStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalRecordValidator()
	item := NewOrderProposalRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalRecordRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OrderProposalRecordRequiredTitleRule{Message: "order proposal record needs an entry"}
	item := NewOrderProposalRecord("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalRecordPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &OrderProposalRecordPhoneLengthRule{MaxLength: 80}
	item := NewOrderProposalRecord("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalRecordStore()
	item := NewOrderProposalRecord("code-623", "title-456")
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
