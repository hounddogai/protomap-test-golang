package rollup

import (
	"strings"
	"testing"
)

func TestStylistAuditStartsInProposed(t *testing.T) {
	item := NewStylistAudit("code-602", "name-25")
	if got, want := item.Status, StylistAuditStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistAuditMovesToApproved(t *testing.T) {
	item := NewStylistAudit("code-602", "name-25")
	if err := item.MoveTo(StylistAuditStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistAuditStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistAuditRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStylistAudit("code-602", "name-25")
	item.Status = StylistAuditStatusWithdrawn
	if err := item.MoveTo(StylistAuditStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistAudit("code-602", "name-25")
	view := ToStylistAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistAuditViews([]*StylistAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
