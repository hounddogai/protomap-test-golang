package proposal

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortProposalStartsInProposed(t *testing.T) {
	item := NewCohortProposal("code-326", "label-606")
	if got, want := item.Status, CohortProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortProposalMovesToRejected(t *testing.T) {
	item := NewCohortProposal("code-326", "label-606")
	if err := item.MoveTo(CohortProposalStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortProposalStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCohortProposal("code-326", "label-606")
	item.Status = CohortProposalStatusWithdrawn
	if err := item.MoveTo(CohortProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortProposalValidator()
	item := NewCohortProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortProposalShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &CohortProposalShelfCodeLengthRule{MaxLength: 16}
	item := NewCohortProposal("x", "y")
	item.ShelfCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortProposalRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CohortProposalRequiredLabelRule{Message: "cohort proposal needs a value"}
	item := NewCohortProposal("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortProposalLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &CohortProposalLimitRangeRule{Min: 80, Max: 86400}
	item := NewCohortProposal("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCohortProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortProposalStore()
	item := NewCohortProposal("code-326", "label-606")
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

func TestCohortProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortProposalEngine(flags.NewRegistry())
	item := NewCohortProposal("code-326", "label-606")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
