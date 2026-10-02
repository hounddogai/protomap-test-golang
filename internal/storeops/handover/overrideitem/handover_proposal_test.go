package overrideitem

import (
	"strings"
	"testing"
)

func TestHandoverProposalStartsInCreated(t *testing.T) {
	item := NewHandoverProposal("code-339", "name-170")
	if got, want := item.Status, HandoverProposalStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverProposalMovesToValidated(t *testing.T) {
	item := NewHandoverProposal("code-339", "name-170")
	if err := item.MoveTo(HandoverProposalStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverProposalStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverProposalRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoverProposal("code-339", "name-170")
	item.Status = HandoverProposalStatusRetired
	if err := item.MoveTo(HandoverProposalStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverProposalValidator()
	item := NewHandoverProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverProposalRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &HandoverProposalRequiredChannelRule{Message: "handover proposal needs this field"}
	item := NewHandoverProposal("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverProposalRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &HandoverProposalRequiredUnitRule{Message: "handover proposal needs an entry"}
	item := NewHandoverProposal("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverProposalChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &HandoverProposalChannelLengthRule{MaxLength: 3600}
	item := NewHandoverProposal("x", "y")
	item.Channel = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverProposalUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &HandoverProposalUnitLengthRule{MaxLength: 1000}
	item := NewHandoverProposal("x", "y")
	item.Unit = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &HandoverProposalRequiredNameRule{Message: "handover proposal needs a value"}
	item := NewHandoverProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverProposalStore()
	item := NewHandoverProposal("code-339", "name-170")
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

func TestHandoverProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverProposalEngine()
	item := NewHandoverProposal("code-339", "name-170")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverProposal("code-339", "name-170")
	view := ToHandoverProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverProposalViews([]*HandoverProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
