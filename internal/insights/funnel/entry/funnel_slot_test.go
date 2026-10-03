package entry

import (
	"strings"
	"testing"
)

func TestFunnelSlotStartsInDraft(t *testing.T) {
	item := NewFunnelSlot("code-394", "label-798")
	if got, want := item.Status, FunnelSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelSlotMovesToPending(t *testing.T) {
	item := NewFunnelSlot("code-394", "label-798")
	if err := item.MoveTo(FunnelSlotStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelSlotStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewFunnelSlot("code-394", "label-798")
	item.Status = FunnelSlotStatusClosed
	if err := item.MoveTo(FunnelSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFunnelSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelSlotStore()
	item := NewFunnelSlot("code-394", "label-798")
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

func TestFunnelSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelSlot("code-394", "label-798")
	view := ToFunnelSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelSlotViews([]*FunnelSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
