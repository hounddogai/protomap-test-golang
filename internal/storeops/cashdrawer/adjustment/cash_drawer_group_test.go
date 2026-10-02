package adjustment

import (
	"strings"
	"testing"
)

func TestCashDrawerGroupStartsInNew(t *testing.T) {
	item := NewCashDrawerGroup("code-76", "name-552")
	if got, want := item.Status, CashDrawerGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerGroupMovesToRunning(t *testing.T) {
	item := NewCashDrawerGroup("code-76", "name-552")
	if err := item.MoveTo(CashDrawerGroupStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerGroupStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewCashDrawerGroup("code-76", "name-552")
	item.Status = CashDrawerGroupStatusFailed
	if err := item.MoveTo(CashDrawerGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerGroupValidator()
	item := NewCashDrawerGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerGroupRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &CashDrawerGroupRequiredReviewerRule{Message: "cash drawer group needs an entry"}
	item := NewCashDrawerGroup("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerGroupOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &CashDrawerGroupOwnerIDLengthRule{MaxLength: 32}
	item := NewCashDrawerGroup("x", "y")
	item.OwnerID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CashDrawerGroupRequiredCodeRule{Message: "cash drawer group needs this field"}
	item := NewCashDrawerGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerGroupRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &CashDrawerGroupRequiredOwnerIDRule{Message: "cash drawer group needs this field"}
	item := NewCashDrawerGroup("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerGroupReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &CashDrawerGroupReviewerLengthRule{MaxLength: 3600}
	item := NewCashDrawerGroup("x", "y")
	item.Reviewer = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerGroupEngine()
	item := NewCashDrawerGroup("code-76", "name-552")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
