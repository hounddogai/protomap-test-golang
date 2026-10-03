package aisleslot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalEndlessAisleSlotStartsInNew(t *testing.T) {
	item := NewRegionalEndlessAisleSlot("code-339", "name-944")
	if got, want := item.Status, RegionalEndlessAisleSlotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalEndlessAisleSlotMovesToFailed(t *testing.T) {
	item := NewRegionalEndlessAisleSlot("code-339", "name-944")
	if err := item.MoveTo(RegionalEndlessAisleSlotStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalEndlessAisleSlotStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalEndlessAisleSlotRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalEndlessAisleSlot("code-339", "name-944")
	item.Status = RegionalEndlessAisleSlotStatusFailed
	if err := item.MoveTo(RegionalEndlessAisleSlotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalEndlessAisleSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalEndlessAisleSlotStore()
	item := NewRegionalEndlessAisleSlot("code-339", "name-944")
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

func TestRegionalEndlessAisleSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalEndlessAisleSlotEngine(flags.NewRegistry())
	item := NewRegionalEndlessAisleSlot("code-339", "name-944")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalEndlessAisleSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalEndlessAisleSlot("code-339", "name-944")
	view := ToRegionalEndlessAisleSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalEndlessAisleSlotViews([]*RegionalEndlessAisleSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
