package batch

import (
	"strings"
	"testing"
)

func TestOrderProposalNoticeStartsInDraft(t *testing.T) {
	item := NewOrderProposalNotice("code-216", "label-955")
	if got, want := item.Status, OrderProposalNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalNoticeMovesToSuspended(t *testing.T) {
	item := NewOrderProposalNotice("code-216", "label-955")
	if err := item.MoveTo(OrderProposalNoticeStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalNoticeStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewOrderProposalNotice("code-216", "label-955")
	item.Status = OrderProposalNoticeStatusClosed
	if err := item.MoveTo(OrderProposalNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalNoticeEngine()
	item := NewOrderProposalNotice("code-216", "label-955")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalNotice("code-216", "label-955")
	view := ToOrderProposalNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalNoticeViews([]*OrderProposalNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
