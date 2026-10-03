package rebateslot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledRebateSlotStartsInDraft(t *testing.T) {
	item := NewScheduledRebateSlot("code-631", "label-222")
	if got, want := item.Status, ScheduledRebateSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledRebateSlotMovesToSuspended(t *testing.T) {
	item := NewScheduledRebateSlot("code-631", "label-222")
	if err := item.MoveTo(ScheduledRebateSlotStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledRebateSlotStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledRebateSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledRebateSlot("code-631", "label-222")
	item.Status = ScheduledRebateSlotStatusClosed
	if err := item.MoveTo(ScheduledRebateSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScheduledRebateSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledRebateSlotStore()
	item := NewScheduledRebateSlot("code-631", "label-222")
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

func TestScheduledRebateSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledRebateSlotEngine(flags.NewRegistry())
	item := NewScheduledRebateSlot("code-631", "label-222")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledRebateSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledRebateSlot("code-631", "label-222")
	view := ToScheduledRebateSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledRebateSlotViews([]*ScheduledRebateSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
