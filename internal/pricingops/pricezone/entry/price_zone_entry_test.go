package entry

import (
	"strings"
	"testing"
)

func TestPriceZoneEntryStartsInNew(t *testing.T) {
	item := NewPriceZoneEntry("code-568", "label-908")
	if got, want := item.Status, PriceZoneEntryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneEntryMovesToQueued(t *testing.T) {
	item := NewPriceZoneEntry("code-568", "label-908")
	if err := item.MoveTo(PriceZoneEntryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneEntryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneEntryRejectsMovesFromFailed(t *testing.T) {
	item := NewPriceZoneEntry("code-568", "label-908")
	item.Status = PriceZoneEntryStatusFailed
	if err := item.MoveTo(PriceZoneEntryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPriceZoneEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneEntryStore()
	item := NewPriceZoneEntry("code-568", "label-908")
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

func TestPriceZoneEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneEntryEngine()
	item := NewPriceZoneEntry("code-568", "label-908")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneEntry("code-568", "label-908")
	view := ToPriceZoneEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneEntryViews([]*PriceZoneEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
