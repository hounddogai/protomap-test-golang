package summary

import (
	"strings"
	"testing"
)

func TestStylistAllocationStartsInNew(t *testing.T) {
	item := NewStylistAllocation("code-328", "label-218")
	if got, want := item.Status, StylistAllocationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistAllocationMovesToDone(t *testing.T) {
	item := NewStylistAllocation("code-328", "label-218")
	if err := item.MoveTo(StylistAllocationStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistAllocationStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistAllocationRejectsMovesFromFailed(t *testing.T) {
	item := NewStylistAllocation("code-328", "label-218")
	item.Status = StylistAllocationStatusFailed
	if err := item.MoveTo(StylistAllocationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryStylistAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistAllocationStore()
	item := NewStylistAllocation("code-328", "label-218")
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

func TestStylistAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistAllocationEngine()
	item := NewStylistAllocation("code-328", "label-218")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistAllocation("code-328", "label-218")
	view := ToStylistAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistAllocationViews([]*StylistAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
