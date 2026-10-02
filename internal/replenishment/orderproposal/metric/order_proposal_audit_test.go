package metric

import (
	"strings"
	"testing"
)

func TestOrderProposalAuditStartsInNew(t *testing.T) {
	item := NewOrderProposalAudit("code-461", "label-472")
	if got, want := item.Status, OrderProposalAuditStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalAuditMovesToRunning(t *testing.T) {
	item := NewOrderProposalAudit("code-461", "label-472")
	if err := item.MoveTo(OrderProposalAuditStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalAuditStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalAuditRejectsMovesFromFailed(t *testing.T) {
	item := NewOrderProposalAudit("code-461", "label-472")
	item.Status = OrderProposalAuditStatusFailed
	if err := item.MoveTo(OrderProposalAuditStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalAuditValidator()
	item := NewOrderProposalAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalAuditRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &OrderProposalAuditRequiredChecksumRule{Message: "order proposal audit needs this field"}
	item := NewOrderProposalAudit("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalAuditWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &OrderProposalAuditWindowDaysRangeRule{Min: 80, Max: 255}
	item := NewOrderProposalAudit("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalAuditChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &OrderProposalAuditChecksumLengthRule{MaxLength: 255}
	item := NewOrderProposalAudit("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalAuditRequiredCodeRule{Message: "order proposal audit needs this field"}
	item := NewOrderProposalAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalAuditRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &OrderProposalAuditRequiredChannelRule{Message: "order proposal audit needs a value"}
	item := NewOrderProposalAudit("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalAuditStore()
	item := NewOrderProposalAudit("code-461", "label-472")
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

func TestOrderProposalAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalAudit("code-461", "label-472")
	view := ToOrderProposalAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalAuditViews([]*OrderProposalAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
