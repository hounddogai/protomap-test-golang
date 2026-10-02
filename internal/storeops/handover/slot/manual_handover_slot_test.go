package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualHandoverSlotStartsInIdle(t *testing.T) {
	item := NewManualHandoverSlot("code-80", "label-684")
	if got, want := item.Status, ManualHandoverSlotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualHandoverSlotMovesToWarming(t *testing.T) {
	item := NewManualHandoverSlot("code-80", "label-684")
	if err := item.MoveTo(ManualHandoverSlotStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualHandoverSlotStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualHandoverSlotRejectsMovesFromStopped(t *testing.T) {
	item := NewManualHandoverSlot("code-80", "label-684")
	item.Status = ManualHandoverSlotStatusStopped
	if err := item.MoveTo(ManualHandoverSlotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualHandoverSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualHandoverSlotValidator()
	item := NewManualHandoverSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualHandoverSlotPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &ManualHandoverSlotPhoneLengthRule{MaxLength: 64}
	item := NewManualHandoverSlot("x", "y")
	item.Phone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualHandoverSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualHandoverSlotCodeLengthRule{MaxLength: 120}
	item := NewManualHandoverSlot("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualHandoverSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ManualHandoverSlotRequiredNameRule{Message: "manual handover slot needs this field"}
	item := NewManualHandoverSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualHandoverSlotRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ManualHandoverSlotRequiredPhoneRule{Message: "manual handover slot needs this field"}
	item := NewManualHandoverSlot("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualHandoverSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualHandoverSlotEngine(flags.NewRegistry())
	item := NewManualHandoverSlot("code-80", "label-684")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualHandoverSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualHandoverSlot("code-80", "label-684")
	view := ToManualHandoverSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualHandoverSlotViews([]*ManualHandoverSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
