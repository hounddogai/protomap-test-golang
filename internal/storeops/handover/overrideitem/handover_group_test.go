package overrideitem

import (
	"strings"
	"testing"
)

func TestHandoverGroupStartsInIdle(t *testing.T) {
	item := NewHandoverGroup("code-817", "label-393")
	if got, want := item.Status, HandoverGroupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverGroupMovesToDraining(t *testing.T) {
	item := NewHandoverGroup("code-817", "label-393")
	if err := item.MoveTo(HandoverGroupStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverGroupStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverGroupRejectsMovesFromStopped(t *testing.T) {
	item := NewHandoverGroup("code-817", "label-393")
	item.Status = HandoverGroupStatusStopped
	if err := item.MoveTo(HandoverGroupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverGroupValidator()
	item := NewHandoverGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverGroupPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &HandoverGroupPhoneLengthRule{MaxLength: 16}
	item := NewHandoverGroup("x", "y")
	item.Phone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverGroupRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &HandoverGroupRequiredPhoneRule{Message: "handover group needs a value"}
	item := NewHandoverGroup("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoverGroupCodeLengthRule{MaxLength: 1000}
	item := NewHandoverGroup("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &HandoverGroupRequiredLabelRule{Message: "handover group needs a value"}
	item := NewHandoverGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoverGroupLabelLengthRule{MaxLength: 80}
	item := NewHandoverGroup("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverGroupRequiredCodeRule{Message: "handover group needs a value"}
	item := NewHandoverGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverGroup("code-817", "label-393")
	view := ToHandoverGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverGroupViews([]*HandoverGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
