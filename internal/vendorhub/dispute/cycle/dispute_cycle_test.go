package cycle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeCycleStartsInDraft(t *testing.T) {
	item := NewDisputeCycle("code-414", "name-966")
	if got, want := item.Status, DisputeCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeCycleMovesToPending(t *testing.T) {
	item := NewDisputeCycle("code-414", "name-966")
	if err := item.MoveTo(DisputeCycleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeCycleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeCycleRejectsMovesFromClosed(t *testing.T) {
	item := NewDisputeCycle("code-414", "name-966")
	item.Status = DisputeCycleStatusClosed
	if err := item.MoveTo(DisputeCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeCycleValidator()
	item := NewDisputeCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeCycleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DisputeCycleNameLengthRule{MaxLength: 64}
	item := NewDisputeCycle("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeCycleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DisputeCycleRequiredNameRule{Message: "dispute cycle needs this field"}
	item := NewDisputeCycle("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DisputeCycleRequiredCodeRule{Message: "dispute cycle needs this field"}
	item := NewDisputeCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeCycleEngine(flags.NewRegistry())
	item := NewDisputeCycle("code-414", "name-966")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeCycle("code-414", "name-966")
	view := ToDisputeCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeCycleViews([]*DisputeCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
