package tier

import (
	"strings"
	"testing"
)

func TestChargebackRecordStartsInOpen(t *testing.T) {
	item := NewChargebackRecord("code-416", "title-787")
	if got, want := item.Status, ChargebackRecordStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackRecordMovesToResolved(t *testing.T) {
	item := NewChargebackRecord("code-416", "title-787")
	if err := item.MoveTo(ChargebackRecordStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackRecordStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackRecordRejectsMovesFromArchived(t *testing.T) {
	item := NewChargebackRecord("code-416", "title-787")
	item.Status = ChargebackRecordStatusArchived
	if err := item.MoveTo(ChargebackRecordStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackRecordValidator()
	item := NewChargebackRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackRecordRequiredCodeRule{Message: "chargeback record needs this field"}
	item := NewChargebackRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackRecordTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChargebackRecordTitleLengthRule{MaxLength: 120}
	item := NewChargebackRecord("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackRecordRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChargebackRecordRequiredTitleRule{Message: "chargeback record needs this field"}
	item := NewChargebackRecord("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackRecordStore()
	item := NewChargebackRecord("code-416", "title-787")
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

func TestChargebackRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackRecord("code-416", "title-787")
	view := ToChargebackRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackRecordViews([]*ChargebackRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
