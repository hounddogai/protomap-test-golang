package policy

import (
	"strings"
	"testing"
)

func TestDemandCycleStartsInIdle(t *testing.T) {
	item := NewDemandCycle("code-874", "title-187")
	if got, want := item.Status, DemandCycleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandCycleMovesToDraining(t *testing.T) {
	item := NewDemandCycle("code-874", "title-187")
	if err := item.MoveTo(DemandCycleStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandCycleStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandCycleRejectsMovesFromStopped(t *testing.T) {
	item := NewDemandCycle("code-874", "title-187")
	item.Status = DemandCycleStatusStopped
	if err := item.MoveTo(DemandCycleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDemandCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandCycleStore()
	item := NewDemandCycle("code-874", "title-187")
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

func TestDemandCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandCycle("code-874", "title-187")
	view := ToDemandCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandCycleViews([]*DemandCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
