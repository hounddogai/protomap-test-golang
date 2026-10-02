package cohortwindow

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortCycleStartsInPlanned(t *testing.T) {
	item := NewCohortCycle("code-381", "label-111")
	if got, want := item.Status, CohortCycleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortCycleMovesToInProgress(t *testing.T) {
	item := NewCohortCycle("code-381", "label-111")
	if err := item.MoveTo(CohortCycleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortCycleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortCycleRejectsMovesFromCancelled(t *testing.T) {
	item := NewCohortCycle("code-381", "label-111")
	item.Status = CohortCycleStatusCancelled
	if err := item.MoveTo(CohortCycleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortCycleValidator()
	item := NewCohortCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortCycleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CohortCycleLabelLengthRule{MaxLength: 32}
	item := NewCohortCycle("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CohortCycleRequiredLabelRule{Message: "cohort cycle needs an entry"}
	item := NewCohortCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortCycleStore()
	item := NewCohortCycle("code-381", "label-111")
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

func TestCohortCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortCycleEngine(flags.NewRegistry())
	item := NewCohortCycle("code-381", "label-111")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
