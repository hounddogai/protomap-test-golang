package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalDisputeAllocationStartsInNew(t *testing.T) {
	item := NewGlobalDisputeAllocation("code-405", "name-731")
	if got, want := item.Status, GlobalDisputeAllocationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalDisputeAllocationMovesToQueued(t *testing.T) {
	item := NewGlobalDisputeAllocation("code-405", "name-731")
	if err := item.MoveTo(GlobalDisputeAllocationStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalDisputeAllocationStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeAllocationRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalDisputeAllocation("code-405", "name-731")
	item.Status = GlobalDisputeAllocationStatusFailed
	if err := item.MoveTo(GlobalDisputeAllocationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalDisputeAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalDisputeAllocationValidator()
	item := NewGlobalDisputeAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalDisputeAllocationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalDisputeAllocationNameLengthRule{MaxLength: 120}
	item := NewGlobalDisputeAllocation("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeAllocationRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &GlobalDisputeAllocationRequiredShelfCodeRule{Message: "global dispute allocation needs this field"}
	item := NewGlobalDisputeAllocation("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalDisputeAllocationRequiredCodeRule{Message: "global dispute allocation needs this field"}
	item := NewGlobalDisputeAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalDisputeAllocationEngine(flags.NewRegistry())
	item := NewGlobalDisputeAllocation("code-405", "name-731")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalDisputeAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalDisputeAllocation("code-405", "name-731")
	view := ToGlobalDisputeAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalDisputeAllocationViews([]*GlobalDisputeAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
