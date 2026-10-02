package proposal

import (
	"strings"
	"testing"
)

func TestUpliftProposalStartsInProposed(t *testing.T) {
	item := NewUpliftProposal("code-365", "label-293")
	if got, want := item.Status, UpliftProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftProposalMovesToApproved(t *testing.T) {
	item := NewUpliftProposal("code-365", "label-293")
	if err := item.MoveTo(UpliftProposalStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftProposalStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewUpliftProposal("code-365", "label-293")
	item.Status = UpliftProposalStatusWithdrawn
	if err := item.MoveTo(UpliftProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryUpliftProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftProposalStore()
	item := NewUpliftProposal("code-365", "label-293")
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

func TestUpliftProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftProposal("code-365", "label-293")
	view := ToUpliftProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftProposalViews([]*UpliftProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
