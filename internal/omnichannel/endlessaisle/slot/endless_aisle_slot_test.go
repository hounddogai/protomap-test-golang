package slot

import (
	"strings"
	"testing"
)

func TestEndlessAisleSlotStartsInPlanned(t *testing.T) {
	item := NewEndlessAisleSlot("code-723", "title-217")
	if got, want := item.Status, EndlessAisleSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleSlotMovesToInProgress(t *testing.T) {
	item := NewEndlessAisleSlot("code-723", "title-217")
	if err := item.MoveTo(EndlessAisleSlotStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleSlotStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewEndlessAisleSlot("code-723", "title-217")
	item.Status = EndlessAisleSlotStatusCancelled
	if err := item.MoveTo(EndlessAisleSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryEndlessAisleSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleSlotStore()
	item := NewEndlessAisleSlot("code-723", "title-217")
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

func TestEndlessAisleSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleSlot("code-723", "title-217")
	view := ToEndlessAisleSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleSlotViews([]*EndlessAisleSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
