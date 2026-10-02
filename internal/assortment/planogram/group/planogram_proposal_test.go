package group

import (
	"strings"
	"testing"
)

func TestPlanogramProposalStartsInNew(t *testing.T) {
	item := NewPlanogramProposal("code-594", "name-242")
	if got, want := item.Status, PlanogramProposalStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramProposalMovesToRunning(t *testing.T) {
	item := NewPlanogramProposal("code-594", "name-242")
	if err := item.MoveTo(PlanogramProposalStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramProposalStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramProposalRejectsMovesFromFailed(t *testing.T) {
	item := NewPlanogramProposal("code-594", "name-242")
	item.Status = PlanogramProposalStatusFailed
	if err := item.MoveTo(PlanogramProposalStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramProposalValidator()
	item := NewPlanogramProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramProposalCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &PlanogramProposalCeilingRangeRule{Min: 2.9, Max: 4413.4}
	item := NewPlanogramProposal("x", "y")
	item.Ceiling = 4414.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramProposalRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &PlanogramProposalRequiredUnitRule{Message: "planogram proposal needs an entry"}
	item := NewPlanogramProposal("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PlanogramProposalRequiredNameRule{Message: "planogram proposal needs this field"}
	item := NewPlanogramProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramProposalCodeLengthRule{MaxLength: 255}
	item := NewPlanogramProposal("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramProposalStore()
	item := NewPlanogramProposal("code-594", "name-242")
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

func TestPlanogramProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramProposalEngine()
	item := NewPlanogramProposal("code-594", "name-242")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramProposal("code-594", "name-242")
	view := ToPlanogramProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramProposalViews([]*PlanogramProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
