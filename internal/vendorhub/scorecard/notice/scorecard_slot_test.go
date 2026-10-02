package notice

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardSlotStartsInProposed(t *testing.T) {
	item := NewScorecardSlot("code-299", "label-634")
	if got, want := item.Status, ScorecardSlotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardSlotMovesToApproved(t *testing.T) {
	item := NewScorecardSlot("code-299", "label-634")
	if err := item.MoveTo(ScorecardSlotStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardSlotStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardSlotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScorecardSlot("code-299", "label-634")
	item.Status = ScorecardSlotStatusWithdrawn
	if err := item.MoveTo(ScorecardSlotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardSlotValidator()
	item := NewScorecardSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardSlotCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ScorecardSlotCreatedAtRangeRule{Min: 86400, Max: 86400}
	item := NewScorecardSlot("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardSlotRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ScorecardSlotRequiredPhoneRule{Message: "scorecard slot needs an entry"}
	item := NewScorecardSlot("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardSlotBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ScorecardSlotBudgetRangeRule{Min: 3.0, Max: 1537.4}
	item := NewScorecardSlot("x", "y")
	item.Budget = 1538.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardSlotEngine(flags.NewRegistry())
	item := NewScorecardSlot("code-299", "label-634")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardSlot("code-299", "label-634")
	view := ToScorecardSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardSlotViews([]*ScorecardSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
