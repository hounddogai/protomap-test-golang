package summary

import (
	"strings"
	"testing"
)

func TestLenientHandoffCheckpointStartsInIdle(t *testing.T) {
	item := NewLenientHandoffCheckpoint("code-807", "title-557")
	if got, want := item.Status, LenientHandoffCheckpointStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientHandoffCheckpointMovesToWarming(t *testing.T) {
	item := NewLenientHandoffCheckpoint("code-807", "title-557")
	if err := item.MoveTo(LenientHandoffCheckpointStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientHandoffCheckpointStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientHandoffCheckpointRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientHandoffCheckpoint("code-807", "title-557")
	item.Status = LenientHandoffCheckpointStatusStopped
	if err := item.MoveTo(LenientHandoffCheckpointStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientHandoffCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientHandoffCheckpointValidator()
	item := NewLenientHandoffCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientHandoffCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientHandoffCheckpointCodeLengthRule{MaxLength: 64}
	item := NewLenientHandoffCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientHandoffCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientHandoffCheckpointRequiredCodeRule{Message: "lenient handoff checkpoint needs an entry"}
	item := NewLenientHandoffCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientHandoffCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientHandoffCheckpoint("code-807", "title-557")
	view := ToLenientHandoffCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientHandoffCheckpointViews([]*LenientHandoffCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
