package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationAssignmentStartsInDraft(t *testing.T) {
	item := NewAllocationAssignment("code-886", "title-854")
	if got, want := item.Status, AllocationAssignmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationAssignmentMovesToActive(t *testing.T) {
	item := NewAllocationAssignment("code-886", "title-854")
	if err := item.MoveTo(AllocationAssignmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationAssignmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationAssignmentRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationAssignment("code-886", "title-854")
	item.Status = AllocationAssignmentStatusClosed
	if err := item.MoveTo(AllocationAssignmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAllocationAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationAssignmentStore()
	item := NewAllocationAssignment("code-886", "title-854")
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

func TestAllocationAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationAssignmentEngine(flags.NewRegistry())
	item := NewAllocationAssignment("code-886", "title-854")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationAssignment("code-886", "title-854")
	view := ToAllocationAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationAssignmentViews([]*AllocationAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
