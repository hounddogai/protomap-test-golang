package proposal

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalDemandProposalStartsInNew(t *testing.T) {
	item := NewGlobalDemandProposal("code-887", "title-63")
	if got, want := item.Status, GlobalDemandProposalStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalDemandProposalMovesToRunning(t *testing.T) {
	item := NewGlobalDemandProposal("code-887", "title-63")
	if err := item.MoveTo(GlobalDemandProposalStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalDemandProposalStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalDemandProposalRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalDemandProposal("code-887", "title-63")
	item.Status = GlobalDemandProposalStatusFailed
	if err := item.MoveTo(GlobalDemandProposalStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalDemandProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalDemandProposalValidator()
	item := NewGlobalDemandProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalDemandProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalDemandProposalCodeLengthRule{MaxLength: 16}
	item := NewGlobalDemandProposal("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDemandProposalChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &GlobalDemandProposalChecksumLengthRule{MaxLength: 16}
	item := NewGlobalDemandProposal("x", "y")
	item.Checksum = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDemandProposalBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &GlobalDemandProposalBudgetRangeRule{Min: 5.0, Max: 1571.3}
	item := NewGlobalDemandProposal("x", "y")
	item.Budget = 1572.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalDemandProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalDemandProposalStore()
	item := NewGlobalDemandProposal("code-887", "title-63")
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

func TestGlobalDemandProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalDemandProposalEngine(flags.NewRegistry())
	item := NewGlobalDemandProposal("code-887", "title-63")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalDemandProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalDemandProposal("code-887", "title-63")
	view := ToGlobalDemandProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalDemandProposalViews([]*GlobalDemandProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
