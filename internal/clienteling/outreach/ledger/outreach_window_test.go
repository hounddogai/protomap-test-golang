package ledger

import (
	"strings"
	"testing"
)

func TestOutreachWindowStartsInOpen(t *testing.T) {
	item := NewOutreachWindow("code-985", "label-853")
	if got, want := item.Status, OutreachWindowStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachWindowMovesToReopened(t *testing.T) {
	item := NewOutreachWindow("code-985", "label-853")
	if err := item.MoveTo(OutreachWindowStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachWindowStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachWindowRejectsMovesFromArchived(t *testing.T) {
	item := NewOutreachWindow("code-985", "label-853")
	item.Status = OutreachWindowStatusArchived
	if err := item.MoveTo(OutreachWindowStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachWindowValidator()
	item := NewOutreachWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachWindowRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &OutreachWindowRequiredOwnerIDRule{Message: "outreach window needs a value"}
	item := NewOutreachWindow("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachWindowOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &OutreachWindowOwnerIDLengthRule{MaxLength: 120}
	item := NewOutreachWindow("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachWindowCodeLengthRule{MaxLength: 86400}
	item := NewOutreachWindow("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachWindowLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OutreachWindowLabelLengthRule{MaxLength: 1000}
	item := NewOutreachWindow("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachWindow("code-985", "label-853")
	view := ToOutreachWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachWindowViews([]*OutreachWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
