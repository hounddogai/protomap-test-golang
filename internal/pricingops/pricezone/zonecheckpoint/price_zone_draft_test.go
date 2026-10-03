package zonecheckpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceZoneDraftStartsInOpen(t *testing.T) {
	item := NewPriceZoneDraft("code-89", "name-672")
	if got, want := item.Status, PriceZoneDraftStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneDraftMovesToReopened(t *testing.T) {
	item := NewPriceZoneDraft("code-89", "name-672")
	if err := item.MoveTo(PriceZoneDraftStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneDraftStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneDraftRejectsMovesFromArchived(t *testing.T) {
	item := NewPriceZoneDraft("code-89", "name-672")
	item.Status = PriceZoneDraftStatusArchived
	if err := item.MoveTo(PriceZoneDraftStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPriceZoneDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneDraftStore()
	item := NewPriceZoneDraft("code-89", "name-672")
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

func TestPriceZoneDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneDraftEngine(flags.NewRegistry())
	item := NewPriceZoneDraft("code-89", "name-672")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneDraft("code-89", "name-672")
	view := ToPriceZoneDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneDraftViews([]*PriceZoneDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
