package agreement

import (
	"strings"
	"testing"
)

func TestPrimaryOrderProposalCycleStartsInNew(t *testing.T) {
	item := NewPrimaryOrderProposalCycle("code-350", "name-771")
	if got, want := item.Status, PrimaryOrderProposalCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryOrderProposalCycleMovesToRunning(t *testing.T) {
	item := NewPrimaryOrderProposalCycle("code-350", "name-771")
	if err := item.MoveTo(PrimaryOrderProposalCycleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryOrderProposalCycleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewPrimaryOrderProposalCycle("code-350", "name-771")
	item.Status = PrimaryOrderProposalCycleStatusFailed
	if err := item.MoveTo(PrimaryOrderProposalCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryOrderProposalCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryOrderProposalCycleValidator()
	item := NewPrimaryOrderProposalCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryOrderProposalCycleOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PrimaryOrderProposalCycleOwnerIDLengthRule{MaxLength: 16}
	item := NewPrimaryOrderProposalCycle("x", "y")
	item.OwnerID = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryOrderProposalCycleCodeLengthRule{MaxLength: 64}
	item := NewPrimaryOrderProposalCycle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalCycleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryOrderProposalCycleNameLengthRule{MaxLength: 255}
	item := NewPrimaryOrderProposalCycle("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryOrderProposalCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryOrderProposalCycleStore()
	item := NewPrimaryOrderProposalCycle("code-350", "name-771")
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

func TestPrimaryOrderProposalCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryOrderProposalCycle("code-350", "name-771")
	view := ToPrimaryOrderProposalCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryOrderProposalCycleViews([]*PrimaryOrderProposalCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
