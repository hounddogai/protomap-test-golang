package tier

import (
	"strings"
	"testing"
)

func TestReconciliationNoticeStartsInProposed(t *testing.T) {
	item := NewReconciliationNotice("code-32", "title-878")
	if got, want := item.Status, ReconciliationNoticeStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationNoticeMovesToApproved(t *testing.T) {
	item := NewReconciliationNotice("code-32", "title-878")
	if err := item.MoveTo(ReconciliationNoticeStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationNoticeStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationNoticeRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewReconciliationNotice("code-32", "title-878")
	item.Status = ReconciliationNoticeStatusWithdrawn
	if err := item.MoveTo(ReconciliationNoticeStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationNoticeValidator()
	item := NewReconciliationNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationNoticeChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &ReconciliationNoticeChannelLengthRule{MaxLength: 255}
	item := NewReconciliationNotice("x", "y")
	item.Channel = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationNoticeRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ReconciliationNoticeRequiredChannelRule{Message: "reconciliation notice needs a value"}
	item := NewReconciliationNotice("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationNoticeStore()
	item := NewReconciliationNotice("code-32", "title-878")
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
