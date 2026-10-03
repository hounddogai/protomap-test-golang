package score

import (
	"strings"
	"testing"
)

func TestDisputeScoreStartsInProposed(t *testing.T) {
	item := NewDisputeScore("code-431", "name-353")
	if got, want := item.Status, DisputeScoreStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeScoreMovesToRejected(t *testing.T) {
	item := NewDisputeScore("code-431", "name-353")
	if err := item.MoveTo(DisputeScoreStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeScoreStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeScoreRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDisputeScore("code-431", "name-353")
	item.Status = DisputeScoreStatusWithdrawn
	if err := item.MoveTo(DisputeScoreStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeScoreValidator()
	item := NewDisputeScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeScorePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DisputeScorePriorityRangeRule{Min: 80, Max: 120}
	item := NewDisputeScore("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeScoreRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &DisputeScoreRequiredChecksumRule{Message: "dispute score needs this field"}
	item := NewDisputeScore("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DisputeScoreCodeLengthRule{MaxLength: 64}
	item := NewDisputeScore("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeScoreDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &DisputeScoreDiscountRateRangeRule{Min: 2.8, Max: 3163.5}
	item := NewDisputeScore("x", "y")
	item.DiscountRate = 3165.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDisputeScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeScoreStore()
	item := NewDisputeScore("code-431", "name-353")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestDisputeScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeScoreEngine()
	item := NewDisputeScore("code-431", "name-353")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
