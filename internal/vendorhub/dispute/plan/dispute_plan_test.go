package plan

import (
	"strings"
	"testing"
)

func TestDisputePlanStartsInOpen(t *testing.T) {
	item := NewDisputePlan("code-400", "label-916")
	if got, want := item.Status, DisputePlanStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputePlanMovesToReopened(t *testing.T) {
	item := NewDisputePlan("code-400", "label-916")
	if err := item.MoveTo(DisputePlanStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputePlanStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputePlanRejectsMovesFromArchived(t *testing.T) {
	item := NewDisputePlan("code-400", "label-916")
	item.Status = DisputePlanStatusArchived
	if err := item.MoveTo(DisputePlanStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDisputePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputePlanStore()
	item := NewDisputePlan("code-400", "label-916")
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

func TestDisputePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputePlan("code-400", "label-916")
	view := ToDisputePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputePlanViews([]*DisputePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
